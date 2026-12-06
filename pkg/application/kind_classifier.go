package application

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"
)

// Stage-2 kind resolution: a multinomial Naive Bayes over the event's text
// surfaces (title, place, address, source slugs), trained at init on a
// silver-labeled dataset (events whose kind came from an exact keyword
// match) plus hand-labeled examples for classes the silver set barely
// covers. Chosen over heavier models because labeled data is small and
// rules+NB is the textbook pair for this regime; see docs of this package.//
// KindSignals carries the text surfaces of an event, in decreasing trust
// order: curated tags beat a title, a title beats where it happens, the
// source URL (whose slugs carry agenda and event words) beats nothing.
type KindSignals struct {
	Title    string
	Keywords []string
	Place    string
	Address  string
	Source   string
}

// kindMargin is the minimum log-probability gap over the runner-up for a
// confident call; contested scores abstain to unknown. Tuned on the
// holdout: 3 buys ~92% precision for ~85% coverage — a wrong kind hides an
// event from its real filter, an abstention only skips every filter.
const kindMargin = 3

// ClassifyKind resolves the event kind: exact keyword rules first (hand
// vocabulary, highest precision), then the trained Naive Bayes fallback
// over the text surfaces.
func ClassifyKind(signals KindSignals) Kind {
	if kind := FirstKindMatch(signals.Keywords); kind != KindUnknown {
		return kind
	}
	return kindNB.classify(signals)
}

//go:embed data/kind_dataset.json
var kindDatasetRaw []byte

// Tokens under two letters carry no kind signal; stopwords are domain
// noise (URL plumbing, venue-agnostic glue words) that the small dataset
// would otherwise learn as class evidence.
var kindStopwords = map[string]bool{
	"le": true, "la": true, "les": true, "de": true, "du": true, "des": true,
	"un": true, "une": true, "et": true, "ou": true, "à": true, "au": true,
	"aux": true, "en": true, "dans": true, "pour": true, "sur": true,
	"avec": true, "par": true, "ce": true, "cet": true, "cette": true,
	"ces": true, "qui": true, "que": true, "dont": true, "où": true,
	"the": true, "of": true, "and": true, "or": true, "for": true, "with": true,
	"www": true, "http": true, "https": true, "com": true, "fr": true,
	"events": true, "event": true, "openagenda": true, "allevents": true,
}

func kindTokens(text string) []string {
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() >= 2 && !kindStopwords[current.String()] {
			tokens = append(tokens, current.String())
		}
		current.Reset()
	}
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) {
			current.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

// kindFeatures turns each surface into unigrams plus adjacent bigrams —
// short event titles lean on multi-word expressions ("vide grenier",
// "rock concert") that unigrams alone split into weak evidence. Bigrams
// never cross surface boundaries.
func kindFeatures(surfaces ...string) []string {
	var features []string
	for _, surface := range surfaces {
		tokens := kindTokens(surface)
		features = append(features, tokens...)
		for i := 0; i+1 < len(tokens); i++ {
			features = append(features, tokens[i]+" "+tokens[i+1])
		}
	}
	return features
}

type kindDataset struct {
	Examples []kindExample `json:"examples"`
}

type kindExample struct {
	Title   string `json:"title"`
	Place   string `json:"place"`
	Address string `json:"address"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
}

type kindNaiveBayes struct {
	// Classes in a fixed order: argmax ties resolve to the earliest one,
	// keeping the output deterministic.
	classes  []Kind
	logPrior map[Kind]float64
	// count[kind][token], total[kind] and the global vocabulary size feed
	// the Laplace-smoothed likelihood P(token|kind).
	counts map[Kind]map[string]int
	totals map[Kind]int
	vocab  int
}

func newKindNaiveBayes(examples []kindExample) *kindNaiveBayes {
	nb := &kindNaiveBayes{
		logPrior: map[Kind]float64{},
		counts:   map[Kind]map[string]int{},
		totals:   map[Kind]int{},
	}
	tokenSet := map[string]bool{}

	for _, example := range examples {
		kind := Kind(example.Kind)
		if _, known := nb.counts[kind]; !known {
			nb.counts[kind] = map[string]int{}
			nb.classes = append(nb.classes, kind)
		}
		for _, feature := range kindFeatures(example.Title, example.Place, example.Address, example.Source) {
			nb.counts[kind][feature]++
			nb.totals[kind]++
			tokenSet[feature] = true
		}
	}

	for _, kind := range nb.classes {
		// Uniform priors: doc-frequency priors let volume classes (movies,
		// concerts) swallow contested titles from rare classes (a Christmas
		// market is not a party because parties are more common).
		nb.logPrior[kind] = math.Log(1 / float64(len(nb.classes)))
	}
	nb.vocab = len(tokenSet)
	return nb
}

func kindDatasetExamples() []kindExample {
	var dataset kindDataset
	if err := json.Unmarshal(kindDatasetRaw, &dataset); err != nil {
		panic(fmt.Sprintf("kind dataset is broken: %v", err))
	}
	return dataset.Examples
}

var kindNB = newKindNaiveBayes(kindDatasetExamples())

// classify scores every class in log space and keeps the best only when it
// clears the runner-up by a margin and rests on at least one known token:
// a wrong kind hides an event from its real category filter, a missing one
// only keeps it out of every filter.
func (nb *kindNaiveBayes) classify(signals KindSignals) Kind {
	kind, _ := nb.score(signals)
	return kind
}

// score returns the decided kind (margin already applied) and the raw gap
// over the runner-up, for evaluation tooling.
func (nb *kindNaiveBayes) score(signals KindSignals) (Kind, float64) {
	features := kindFeatures(signals.Title, signals.Place, signals.Address, signals.Source)

	type scored struct {
		kind  Kind
		score float64
	}
	// Standard multinomial NB: every class scores EVERY feature (Laplace
	// smoothing keeps unseen features a small penalty, not a skip), so a
	// class ignoring the document's words loses ground.
	scores := make([]scored, 0, len(nb.classes))
	for _, kind := range nb.classes {
		scores = append(scores, scored{kind: kind, score: nb.logPrior[kind]})
	}
	knownFeatures := 0
	for _, feature := range features {
		inVocab := false
		for i, kind := range nb.classes {
			count := nb.counts[kind][feature]
			if count > 0 {
				inVocab = true
			}
			denominator := float64(nb.totals[kind] + nb.vocab)
			scores[i].score += math.Log((float64(count) + 1) / denominator)
		}
		if inVocab {
			knownFeatures++
		}
	}
	if knownFeatures == 0 {
		return KindUnknown, 0
	}

	best, rest := scores[0], scores[1]
	if rest.score > best.score {
		best, rest = rest, best
	}
	for _, candidate := range scores[2:] {
		if candidate.score > best.score {
			rest = best
			best = candidate
		} else if candidate.score > rest.score {
			rest = candidate
		}
	}
	if best.score-rest.score < kindMargin {
		return KindUnknown, best.score - rest.score
	}
	return best.kind, best.score - rest.score
}
