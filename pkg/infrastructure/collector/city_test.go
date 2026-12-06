package collector

import "testing"

func TestCityFromFrenchAddress(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "7 Place de la Rotonde 75001 Paris", want: "Paris"},
		{input: "43 Rue Saint-Honoré, 75001 Paris, France", want: "Paris"},
		{input: "43 Rue Saint-Honoré, 75001, Paris, France", want: "Paris"},
		{input: "92300 Levallois-Perret", want: "Levallois-Perret"},
		{input: "1 Avenue des Champs, 44100 Nantes France", want: "Nantes"},
		{input: "12 Rue du 8 Mai 1945, 35000 Rennes", want: "Rennes"},
		{input: "2 Rue de la Gare 68100 Mulhouse CEDEX", want: "Mulhouse"},
		{input: "2 Rue de la Gare, 75001 Paris CEDEX 1", want: "Paris"},
		{input: "79, rue de la République 69002 Lyon 1er arrondissement", want: "Lyon"},
		{input: "8-16, rue du Colonel-Pierre-Avia 75015 Paris 15e arrondissement", want: "Paris"},
		{input: "10 Rue de la République 13002 Marseille 2ème arrondissement", want: "Marseille"},
		{input: "12 Rue de la Paix", want: ""},
		{input: "12 Rue de la Paix, 75001", want: ""},
		{input: "75001, France", want: ""},
		{input: "   ", want: ""},
		{input: "", want: ""},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := cityFromFrenchAddress(test.input); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}
