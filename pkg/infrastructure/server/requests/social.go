package requests

import (
	"encoding/json"
	"html/template"

	"github.com/leorolland/sortir.in/pkg/application"
)

// ogDefaultImagePath is the site-wide fallback preview image, served from the
// UI's static assets. Crawlers ignore relative og:image URLs, so pages always
// render it resolved against the request's base URL.
const ogDefaultImagePath = "/og-default.png"

// ogImageOf returns the event's own image when the source provided one, the
// absolute fallback otherwise.
func ogImageOf(img, base string) string {
	if img != "" {
		return img
	}
	return base + ogDefaultImagePath
}

// firstEventImage returns the image of the first event that carries one, or ""
// when none does — the city pages preview with the first illustrated event.
func firstEventImage(events []application.CityEvent) string {
	for _, event := range events {
		if event.Img != "" {
			return event.Img
		}
	}
	return ""
}

// breadcrumb is one crumb of a BreadcrumbList: Name is the visible label, URL
// the page it points to. The current page — the last crumb — has no URL.
type breadcrumb struct {
	Name string
	URL  string
}

type jsonLDBreadcrumbItem struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Item     string `json:"item,omitempty"`
}

type jsonLDBreadcrumb struct {
	Context string                 `json:"@context"`
	Type    string                 `json:"@type"`
	Items   []jsonLDBreadcrumbItem `json:"itemListElement"`
}

// buildBreadcrumbJSONLD serializes a schema.org BreadcrumbList with 1-based
// positions. Like buildJSONLD, json.Marshal escapes <, > and & by default, so
// a crumb name can never break out of the <script> tag it is injected into.
func buildBreadcrumbJSONLD(crumbs []breadcrumb) (template.JS, error) {
	items := make([]jsonLDBreadcrumbItem, len(crumbs))
	for i, crumb := range crumbs {
		items[i] = jsonLDBreadcrumbItem{
			Type:     "ListItem",
			Position: i + 1,
			Name:     crumb.Name,
			Item:     crumb.URL,
		}
	}

	payload, err := json.Marshal(jsonLDBreadcrumb{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		Items:   items,
	})
	if err != nil {
		return "", err
	}
	return template.JS(payload), nil
}
