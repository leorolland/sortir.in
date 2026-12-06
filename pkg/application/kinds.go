package application

import (
	"strings"
)

type Kind string

const (
	KindUnknown        Kind = "unknown" // Default kind
	KindConcert        Kind = "concert"
	KindTheater        Kind = "theater"
	KindMovie          Kind = "movie"
	KindFestival       Kind = "festival"
	KindParty          Kind = "party"
	KindKaraoke        Kind = "karaoke"
	KindBusiness       Kind = "business"
	KindFoodDrinks     Kind = "food-drinks"
	KindSports         Kind = "sports"
	KindExhibitions    Kind = "exhibitions"
	KindHealthWellness Kind = "health-wellness"
	KindCircus         Kind = "circus"
	KindWorkshop       Kind = "workshop"
	KindFleaMarket     Kind = "flea-market"
	KindMarket         Kind = "market"
	KindSolidarity     Kind = "solidarity"
)

func KindFromString(s string) Kind {
	s = strings.ToLower(s)

	switch s {
	case "movie", "movies", "ecrans", "cinema", "ciné", "cinéma", "projection", "film":
		return KindMovie
	case "concert", "concerts", "spectacle musical", "musique", "music",
		"rap", "jazz", "pop", "rock", "metal", "electro", "classical", "classique",
		"chanson", "slam", "folk", "blues", "funk", "reggae", "hip-hop", "techno",
		"house", "dj", "opera", "opéra":
		return KindConcert
	case "festival", "festivals":
		return KindFestival
	case "theater", "theaters", "théâtre", "theatre", "humour", "comedy", "comédie",
		"stand-up", "spectacle", "cabaret", "conte", "poetry", "poésie",
		"performing-arts", "performances", "jeune public":
		return KindTheater
	case "solidarité":
		return KindSolidarity
	case "party", "dance", "live-music", "parties", "danse", "christmas", "noël", "entertainment":
		return KindParty
	case "karaoke":
		return KindKaraoke
	case "business", "meetups", "workshops", "technology":
		return KindBusiness
	case "food-drinks", "gourmand":
		return KindFoodDrinks
	case "sports", "sport", "matchs", "sportifs", "course", "randonnée", "randonnées", "rando", "vélo", "velo", "yoga", "fitness", "running":
		return KindSports
	case "exhibitions", "expo", "exposition", "expositions", "conférence", "conférences", "conferences", "salon", "art contemporain", "history", "histoire":
		return KindExhibitions
	case "health-wellness":
		return KindHealthWellness
	case "cirque":
		return KindCircus
	case "workshop", "atelier", "littérature", "enfants", "loisirs", "nature", "filmmaking":
		return KindWorkshop
	case "market", "marché", "marché alimentaire":
		return KindMarket
	case "brocante":
		return KindFleaMarket
	}
	return KindUnknown
}

func FirstKindMatch(s []string) Kind {
	for _, kindString := range s {
		kind := KindFromString(kindString)
		if kind != KindUnknown {
			return kind
		}
	}
	return KindUnknown
}
