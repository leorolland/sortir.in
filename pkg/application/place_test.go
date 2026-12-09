package application

import "testing"

func TestPlaceIsValid(t *testing.T) {
	valid := Place{
		Name: "Centre Pompidou",
		URL:  "https://data.datatourisme.fr/31/6b0e7318",
		Loc:  EventLocation{Lat: 48.86, Lon: 2.35},
	}
	if !valid.IsValid() {
		t.Error("a place with name, url and location must be valid")
	}

	for name, mutation := range map[string]Place{
		"missing name": {URL: valid.URL, Loc: valid.Loc},
		"missing url":  {Name: valid.Name, Loc: valid.Loc},
		"missing loc":  {Name: valid.Name, URL: valid.URL},
	} {
		if mutation.IsValid() {
			t.Errorf("%s must be invalid", name)
		}
	}
}
