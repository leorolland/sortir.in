// Package templates holds the server-rendered HTML templates. They are
// embedded in the binary so the single-binary deployment serves public pages
// without external assets.
package templates

import (
	"embed"
	"html/template"
)

//go:embed event.html city.html cities.html gone.html
var files embed.FS

// Event is the parsed template of the public event page (GET /e/{id}).
var Event = template.Must(template.ParseFS(files, "event.html"))

// Gone is the parsed template of the 410 page served for unknown or purged
// event ids (GET /e/{id}).
var Gone = template.Must(template.ParseFS(files, "gone.html"))

// City is the parsed template of the per-city hub page (GET /villes/{slug}/).
var City = template.Must(template.ParseFS(files, "city.html"))

// Cities is the parsed template of the cities index page (GET /villes/).
var Cities = template.Must(template.ParseFS(files, "cities.html"))
