package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

//go:embed templates
var templates embed.FS

// crumb is one item of the trail in the header.
type crumb struct{ Label, URL string }

// page is what every template gets.
type page struct {
	Title      string
	Subtitle   string
	Breadcrumb []crumb
	Active     string // current item of the menu
	Data       any

	Theme  string // light, dark or system
	Path   string // to come back after switching the theme
	Notice string // short message left by the previous request
}

// ThemeClass is the class of <html>; without one the page follows the system.
func (p page) ThemeClass() string {
	if p.Theme == "system" {
		return ""
	}
	return p.Theme
}

func amount(cents int64) string { return strings.TrimPrefix(br.FormatBRL(cents), "R$ ") }

var funcs = ui.Funcs(template.FuncMap{
	"asset":         asset,
	"brl":           br.FormatBRL,
	"amount":        amount,
	"kindLabel":     itinerary.KindLabel,
	"categoryLabel": itinerary.CategoryLabel,
	"zoneLabel":     itinerary.ZoneLabel,
	"kindIcon": func(kind string) string {
		return map[string]string{"flight": "plane", "hotel": "hotel", "bus": "bus", "tour": "map"}[kind]
	},
	"stageLabel": func(stage string) string {
		return map[string]string{"upcoming": "Vai acontecer", "ongoing": "Acontecendo", "done": "Já foi"}[stage]
	},
	// "2027-03-10T22:40" → "10/03 22:40"
	"moment": func(s string) string {
		if len(s) < 16 {
			return s
		}
		return s[8:10] + "/" + s[5:7] + " " + s[11:16]
	},
	"duration": func(d time.Duration) string {
		if d <= 0 || d >= 24*time.Hour { // the length of a hotel stay in hours helps nobody
			return ""
		}
		return fmt.Sprintf("%dh%02d", int(d.Hours()), int(d.Minutes())%60)
	},
})

type renderer struct {
	screens map[string]*template.Template
	secure  bool
}

// newRenderer compiles every template once and panics if one is broken.
func newRenderer(secure bool) *renderer {
	rd := &renderer{screens: map[string]*template.Template{}, secure: secure}
	files, err := fs.Glob(templates, "templates/*.html")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".html")
		if name != "base" {
			rd.screens[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(templates,
				"templates/base.html", "templates/partials/*.html", "templates/components/*.html", f))
		}
	}
	return rd
}

// draw writes a screen: whole, or only its modal when htmx asked for one.
func (rd *renderer) draw(w http.ResponseWriter, r *http.Request, status int, name string, p page) error {
	t := rd.screens[name]
	p.Theme, p.Path = themeOf(r), r.URL.Path
	root := "base"
	switch {
	case name == "home":
		root = "home"
	case ui.InModal(r) && t.Lookup("modal") != nil:
		root = "modal"
	case ui.InModal(r): // no modal version (not found): show it in the page behind
		w.Header().Set("HX-Retarget", "#content")
		root = "content"
	default:
		p.Notice = ui.ReadNotice(w, r, rd.secure)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, root, p); err != nil {
		return fmt.Errorf("draw %s: %w", name, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	buf.WriteTo(w)
	return nil
}

func (q *request) draw(status int, name string, p page) error {
	return q.rd.draw(q.w, q.r, status, name, p)
}

func (q *request) notFound() {
	err := q.draw(http.StatusNotFound, "not_found", page{
		Title: "Não encontrada", Subtitle: "Essa página não existe ou foi apagada.", Breadcrumb: []crumb{{Label: "Não encontrada"}},
	})
	if err != nil {
		slog.Error("not found page", "err", err)
	}
}

// inTrip fills the parts of the page shared by everything inside a trip.
func inTrip(t trip.Trip, title string, data any) page {
	p := page{Title: title + " · " + t.Name, Subtitle: strings.Join(t.Destinations, ", "), Active: "/trips", Data: data}
	p.Breadcrumb = []crumb{{"Viagens", "/trips"}, {t.Name, "/trips/" + t.ID}, {Label: title}}
	return p
}

func themeOf(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil && (c.Value == "light" || c.Value == "dark") {
		return c.Value
	}
	return "system"
}
