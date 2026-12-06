package collector

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/leorolland/sortir.in/pkg/application"
)

func loadJDSFixture(t *testing.T, filename string) string {
	t.Helper()

	raw, err := os.ReadFile("testdata/" + filename)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	return string(raw)
}

func jdsParis(t *testing.T) *time.Location {
	t.Helper()
	paris, err := time.LoadLocation(jdsParisLocation)
	if err != nil {
		t.Fatalf("failed to load Paris location: %v", err)
	}
	return paris
}

func TestJDSInFrance(t *testing.T) {
	cases := []struct {
		name string
		loc  application.CollectLocation
		want bool
	}{
		{"Paris", application.CollectLocation{City: "Paris", Lat: 48.8566, Lon: 2.3522}, true},
		{"Lyon", application.CollectLocation{City: "Lyon", Lat: 45.7640, Lon: 4.8357}, true},
		{"Ajaccio (Corsica)", application.CollectLocation{City: "Ajaccio", Lat: 41.9192, Lon: 8.7386}, true},
		// In-box slugs JDS does not cover (Brussels, Geneva) are stopped by
		// the agenda h1 marker, not by the pre-gate.
		{"Brussels", application.CollectLocation{City: "Brussels", Lat: 50.8503, Lon: 4.3517}, true},
		{"Geneva", application.CollectLocation{City: "Geneva", Lat: 46.2044, Lon: 6.1432}, true},
		{"London", application.CollectLocation{City: "London", Lat: 51.5074, Lon: -0.1278}, false},
		{"Berlin", application.CollectLocation{City: "Berlin", Lat: 52.5200, Lon: 13.4050}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := jdsInFrance(tc.loc); got != tc.want {
				t.Errorf("jdsInFrance(%v) = %v, want %v", tc.loc.City, got, tc.want)
			}
		})
	}
}

func TestJDSCityAgendaMarker(t *testing.T) {
	real := loadJDSFixture(t, "jds_agenda_lyon.html")
	if !jdsCityAgendaMarker.MatchString(real) {
		t.Error("Lyon agenda should carry the city h1 marker")
	}
	for _, filename := range []string{"jds_agenda_not_a_city.html"} {
		body := loadJDSFixture(t, filename)
		if jdsCityAgendaMarker.MatchString(body) {
			t.Errorf("%s should not carry the city h1 marker", filename)
		}
	}
}

func TestJDSCitySlug(t *testing.T) {
	cases := map[string]string{
		"Paris":            "paris",
		"Lyon":             "lyon",
		"Saint-Étienne":    "saint-etienne",
		"Aix-en-Provence":  "aix-en-provence",
		"Clermont-Ferrand": "clermont-ferrand",
		"Le Havre":         "le-havre",
		"Nîmes":            "nimes",
	}
	for city, want := range cases {
		if got := jdsCitySlug(city); got != want {
			t.Errorf("jdsCitySlug(%q) = %q, want %q", city, got, want)
		}
	}
}

func TestJDSCardEndDate(t *testing.T) {
	paris := jdsParis(t)
	cases := []struct {
		text    string
		want    string
		wantOK  bool
	}{
		{"Le 06/12/2026", "2026-12-06 23:59:59", true},
		{"Jusqu'au 03/01/2027", "2027-01-03 23:59:59", true},
		{" 12/12/2026 → 30/05/2027", "2027-05-30 23:59:59", true},
		{"Décembre 2026", "2026-12-31 23:59:59", true},
		{"Février 2027", "2027-02-28 23:59:59", true},
		{"", "", false},
		{"Programmation inconnue", "", false},
	}
	for _, tc := range cases {
		got, ok := jdsCardEndDate(tc.text, paris)
		if ok != tc.wantOK {
			t.Errorf("jdsCardEndDate(%q) ok = %v, want %v", tc.text, ok, tc.wantOK)
			continue
		}
		if ok && got.Format("2006-01-02 15:04:05") != tc.want {
			t.Errorf("jdsCardEndDate(%q) = %s, want %s", tc.text, got.Format("2006-01-02 15:04:05"), tc.want)
		}
	}
}

func TestJDSParseCards(t *testing.T) {
	body := loadJDSFixture(t, "jds_agenda_lyon.html")
	cards := jdsParseCards(body)
	if len(cards) < 10 {
		t.Fatalf("expected a dozen cards, got %d", len(cards))
	}

	find := func(title string) jdsCard {
		t.Helper()
		for _, card := range cards {
			if card.Title == title {
				return card
			}
		}
		t.Fatalf("card %q not found", title)
		return jdsCard{}
	}

	lumieres := find("Fête des Lumières à Lyon 2026")
	if !strings.HasSuffix(lumieres.URL, "fete-des-lumieres-lyon-170421_A") {
		t.Errorf("unexpected URL: %s", lumieres.URL)
	}
	if lumieres.DateText != "Jusqu'au 08/12/2026" {
		t.Errorf("unexpected date text: %q", lumieres.DateText)
	}
	if !strings.HasSuffix(lumieres.Category, "fetes-populaires-et-traditionnelles-139_B") {
		t.Errorf("unexpected category: %s", lumieres.Category)
	}
	if lumieres.CategoryText != "Fêtes à Lyon" {
		t.Errorf("unexpected category text: %q", lumieres.CategoryText)
	}

	papa := find("Papa Roach")
	if papa.DateText != "Le 06/12/2026" {
		t.Errorf("unexpected date text: %q", papa.DateText)
	}
	if !strings.HasSuffix(papa.Category, "rock-111_B") {
		t.Errorf("unexpected category: %s", papa.Category)
	}

	for _, card := range cards {
		if strings.Contains(card.URL, "/actu/") {
			t.Errorf("editorial card leaked: %s", card.URL)
		}
	}
}

func TestJDSCategoryWords(t *testing.T) {
	cases := map[string][]string{
		"https://www.jds.fr/rhone/agenda/manifestations-fetes-festivals-137_B": {"manifestations", "fetes", "festivals"},
		"https://www.jds.fr/rhone/agenda/expositions-471_B":                    {"expositions"},
		"https://www.jds.fr/rhone/agenda/marches-de-noel-300_B":                {"marches", "de", "noel"},
	}
	for url, want := range cases {
		got := jdsCategoryWords(url)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("jdsCategoryWords(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestJDSEventFromHTML(t *testing.T) {
	paris := jdsParis(t)
	body := loadJDSFixture(t, "jds_event_luminescences.html")
	card := jdsCard{
		URL:          "https://www.jds.fr/manifestations/luminescences-amneville-1187249_A",
		Category:     "https://www.jds.fr/moselle/agenda/manifestations-fetes-festivals-137_B",
		CategoryText: "Manifestations en Moselle",
	}

	event, err := jdsEventFromHTML(body, card, paris)
	if err != nil {
		t.Fatalf("jdsEventFromHTML: %v", err)
	}

	if event.Name != "Festival Luminescences au Zoo d'Amnéville" {
		t.Errorf("name = %q", event.Name)
	}
	if event.Kind != application.KindFestival {
		t.Errorf("kind = %q, want festival", event.Kind)
	}

	expectedBegin := time.Date(2026, 10, 17, 0, 0, 0, 0, paris)
	if !event.Begin.Equal(expectedBegin) {
		t.Errorf("begin = %s, want %s", event.Begin.Format(time.RFC3339), expectedBegin.Format(time.RFC3339))
	}
	expectedEnd := time.Date(2027, 3, 27, 23, 59, 59, 0, paris)
	if !event.End.Equal(expectedEnd) {
		t.Errorf("end = %s, want %s", event.End.Format(time.RFC3339), expectedEnd.Format(time.RFC3339))
	}

	if event.Loc.Lat < 49.24 || event.Loc.Lat > 49.25 {
		t.Errorf("lat = %f", event.Loc.Lat)
	}
	if event.Loc.Lon < 6.13 || event.Loc.Lon > 6.15 {
		t.Errorf("lon = %f", event.Loc.Lon)
	}
	if event.Loc.City != "Amnéville" {
		t.Errorf("city = %q", event.Loc.City)
	}
	if event.Place != "Zoo d'Amnéville" {
		t.Errorf("place = %q", event.Place)
	}
	if !strings.Contains(event.Address, "1 rue du Tigre") || !strings.Contains(event.Address, "57360") {
		t.Errorf("address = %q", event.Address)
	}
	if event.Price == nil || *event.Price != 20 {
		t.Errorf("price = %v, want 20", event.Price)
	}
	if event.PriceCurrency == nil || *event.PriceCurrency != "EUR" {
		t.Errorf("currency = %v, want EUR", event.PriceCurrency)
	}
	if event.Source != card.URL {
		t.Errorf("source = %q, want %q", event.Source, card.URL)
	}
	if !strings.Contains(event.Img, "festival-luminescences") {
		t.Errorf("img = %q", event.Img)
	}
}

func TestJDSEventFromHTMLConcert(t *testing.T) {
	paris := jdsParis(t)
	// Christophe Maé: datetime startDate with offset, date-only endDate.
	body, err := os.ReadFile("/tmp/jds-single.html")
	if err != nil {
		t.Skip("detail fixture only available locally")
	}
	card := jdsCard{
		URL:          "https://www.jds.fr/lyon/concerts/chanson-francaise/christophe-mae-tournee-1219587_A",
		Category:     "https://www.jds.fr/rhone/agenda/chanson-francaise-136_B",
		CategoryText: "Chanson française à Lyon",
	}

	event, err := jdsEventFromHTML(string(body), card, paris)
	if err != nil {
		t.Fatalf("jdsEventFromHTML: %v", err)
	}

	if event.Kind != application.KindConcert {
		t.Errorf("kind = %q, want concert", event.Kind)
	}
	expectedBegin := time.Date(2026, 12, 11, 20, 0, 0, 0, paris)
	if !event.Begin.Equal(expectedBegin) {
		t.Errorf("begin = %s, want %s", event.Begin.Format(time.RFC3339), expectedBegin.Format(time.RFC3339))
	}
	expectedEnd := time.Date(2027, 2, 11, 23, 59, 59, 0, paris)
	if !event.End.Equal(expectedEnd) {
		t.Errorf("end = %s, want %s", event.End.Format(time.RFC3339), expectedEnd.Format(time.RFC3339))
	}
	if event.Place != "LDLC Arena" {
		t.Errorf("place = %q", event.Place)
	}
}
