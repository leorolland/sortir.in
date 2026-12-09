package application

// PlaceKind classifies permanent places. It is separate from Kind (event
// categories): a museum is a venue, not an event kind, and the map renders
// place pins with their own discreet set of images.
type PlaceKind string

const (
	PlaceKindUnknown  PlaceKind = "unknown"
	PlaceKindMuseum   PlaceKind = "museum"
	// Culture covers venues hosting shows and reading: cinemas, theaters,
	// libraries, mediatheques.
	PlaceKindCulture  PlaceKind = "culture"
	// Leisure covers sports and amusement venues: pools, theme parks, zoos,
	// golf courses.
	PlaceKindLeisure  PlaceKind = "leisure"
	// Nature covers parks, gardens and natural heritage sites.
	PlaceKindNature   PlaceKind = "nature"
	// Heritage covers religious and historic buildings visitable as venues.
	PlaceKindHeritage PlaceKind = "heritage"
)
