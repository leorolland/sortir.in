package application

import (
	"fmt"
	"testing"
)

// holdout reserves ~10% of the examples (hash-split, deterministic) for the
// accuracy assertion, mirroring how the classifier will see unseen titles.
func holdoutSplit(examples []kindExample) (train, test []kindExample) {
	for _, example := range examples {
		sum := 0
		for _, r := range example.Title {
			sum = (sum + int(r)) % 10
		}
		if sum == 0 {
			test = append(test, example)
		} else {
			train = append(train, example)
		}
	}
	return train, test
}

func TestKindNaiveBayesAccuracy(t *testing.T) {
	examples := kindDatasetExamples()
	train, test := holdoutSplit(examples)

	// Predictions are precomputed once: the margin only decides, it never
	// re-scores, so one pass feeds the whole trade-off curve.
	type prediction struct {
		got, want Kind
		marginGap float64
	}
	predictions := make([]prediction, 0, len(test))
	nb := newKindNaiveBayes(train)
	for _, example := range test {
		got, gap := nb.score(KindSignals{
			Title:   example.Title,
			Place:   example.Place,
			Address: example.Address,
			Source:  example.Source,
		})
		predictions = append(predictions, prediction{got: got, want: Kind(example.Kind), marginGap: gap})
	}

	t.Logf("%6s | %9s | %9s | %s", "margin", "precision", "coverage", "note")
	productionPrecision, productionCoverage := 0.0, 0.0
	for _, margin := range []float64{0, 0.25, 0.5, 1, 2, 3, 4} {
		correct, answered, classified := 0, 0, 0
		for _, p := range predictions {
			if p.marginGap < margin {
				continue // abstains at this margin
			}
			answered++
			if p.got == p.want {
				correct++
			}
			if p.got != KindUnknown {
				classified++
			}
		}
		var precision, coverage float64
		if answered > 0 {
			precision = 100 * float64(correct) / float64(answered)
		}
		coverage = 100 * float64(classified) / float64(len(predictions))
		t.Logf("%6.2f | %8.1f%% | %8.1f%% | %d/%d answered", margin, precision, coverage, answered, len(predictions))
		if margin == kindMargin {
			productionPrecision, productionCoverage = precision, coverage
		}
	}
	if productionPrecision < 88 {
		t.Errorf("precision at the production margin %.1f%% dropped below the 88%% floor", productionPrecision)
	}
	if productionCoverage < 80 {
		t.Errorf("coverage at the production margin %.1f%% dropped below the 80%% floor", productionCoverage)
	}
	if got := nb.classify(KindSignals{Title: "CORALIE FISCHER"}); got != KindUnknown {
		t.Errorf("expected unknown for a signal-less title, got %s", got)
	}
}

func TestClassifyKind(t *testing.T) {
	tests := map[string]struct {
		signals  KindSignals
		expected Kind
	}{
		"exact keyword wins before the model": {
			signals:  KindSignals{Keywords: []string{"Exposition"}},
			expected: KindExhibitions,
		},
		"title alone carries a strong word": {
			signals:  KindSignals{Title: "South Comedy Club 10/12 19H30"},
			expected: KindTheater,
		},
		"mixed title resolves to the strongest family": {
			signals:  KindSignals{Title: "Marché de Noël et Fête des Lumières 2026"},
			expected: KindMarket,
		},
		"source slug classifies a keyword-less agenda": {
			signals: KindSignals{
				Title:  "Du cœur à l'ouvrage : dans l'intimité du travail des archéologues",
				Source: "https://openagenda.com/bicentenaire-photographie-fr/events/du-coeur-a-l-ouvrage-123",
			},
			expected: KindExhibitions,
		},
		"keywords resolve before the model sees the title": {
			signals: KindSignals{
				Title:    "Autour du piano",
				Keywords: []string{"Randonnée"},
			},
			expected: KindSports,
		},
		"no signal at all abstains": {
			signals:  KindSignals{Title: "CORALIE FISCHER"},
			expected: KindUnknown,
		},
		"fragment words do not match": {
			signals:  KindSignals{Title: "Art contemporain et écritures contemporaines"},
			expected: KindUnknown,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			actual := ClassifyKind(test.signals)
			if actual != test.expected {
				t.Errorf("expected %s, got %s", test.expected, actual)
			}
		})
	}
}

func TestClassifyKindDeterministic(t *testing.T) {
	signals := KindSignals{
		Title:  "Les Voisins - cabaret du Père-Lachaise",
		Source: "https://openagenda.com/exemple/events/les-voisins-cabaret-456",
	}
	first := ClassifyKind(signals)
	for i := 0; i < 20; i++ {
		if got := ClassifyKind(signals); got != first {
			t.Fatalf("unstable classification: %s then %s", first, got)
		}
	}
	if first == KindUnknown {
		t.Log(fmt.Sprintf("note: %q abstains; determinism is still asserted", "Les Voisins"))
	}
}
