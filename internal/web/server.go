// Package web is the site: routes, pages and HTTP security.
package web

import (
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/nathannfs/travel-hub/internal/cuid"
	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/demo"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

//go:embed static
var static embed.FS

// Config of the site.
type Config struct {
	Pool   *demo.Pool
	Now    func() time.Time
	Secure bool // HTTPS: Secure cookies and HSTS. Off only for local use.
}

type server struct {
	Config
	rd *renderer
}

const (
	copyCookie  = "travelhub_copy"
	themeCookie = "theme"
)

// Everything comes from this server, except links the visitor clicks.
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; " +
	"form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// New builds the site.
func New(cfg Config) http.Handler {
	s := &server{Config: cfg, rd: newRenderer(cfg.Secure)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	files, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", cached(http.StripPrefix("/static/", serveCSS(http.FileServerFS(files)))))
	s.routes(mux)
	return s.headers(http.NewCrossOriginProtection().Handler(mux))
}

func (s *server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("POST /demo", s.start)
	mux.HandleFunc("POST /theme", s.theme)

	page := func(pattern string, h handler) { mux.HandleFunc(pattern, s.withCopy(h)) }
	page("GET /trips", (*request).trips)
	page("GET /trips/new", (*request).newTrip)
	page("POST /trips", (*request).createTrip)
	page("GET /trips/{id}", (*request).timeline)
	page("GET /trips/{id}/edit", (*request).editTrip)
	page("POST /trips/{id}", (*request).updateTrip)
	page("GET /trips/{id}/delete", (*request).confirmTripDelete)
	page("POST /trips/{id}/delete", (*request).deleteTrip)
	page("GET /trips/{id}/items/new", (*request).newItem)
	page("POST /trips/{id}/items", (*request).createItem)
	page("GET /trips/{id}/items/{entry}/edit", (*request).editItem)
	page("POST /trips/{id}/items/{entry}", (*request).updateItem)
	page("GET /trips/{id}/items/{entry}/delete", (*request).confirmItemDelete)
	page("POST /trips/{id}/items/{entry}/delete", (*request).deleteItem)
	page("GET /trips/{id}/expenses", (*request).expenses)
	page("GET /trips/{id}/expenses/new", (*request).newExpense)
	page("POST /trips/{id}/expenses", (*request).createExpense)
	page("GET /trips/{id}/expenses/{entry}/edit", (*request).editExpense)
	page("POST /trips/{id}/expenses/{entry}", (*request).updateExpense)
	page("GET /trips/{id}/expenses/{entry}/delete", (*request).confirmExpenseDelete)
	page("POST /trips/{id}/expenses/{entry}/delete", (*request).deleteExpense)
	page("GET /trips/{id}/split", (*request).split)
	page("GET /trips/{id}/people/new", (*request).newPerson)
	page("POST /trips/{id}/people", (*request).createPerson)
	page("GET /trips/{id}/people/{entry}/edit", (*request).editPerson)
	page("POST /trips/{id}/people/{entry}", (*request).updatePerson)
	page("GET /trips/{id}/people/{entry}/delete", (*request).confirmPersonDelete)
	page("POST /trips/{id}/people/{entry}/delete", (*request).deletePerson)
	page("GET /reset", (*request).confirmReset)
	page("/", func(*request) error { return db.ErrNotFound })
}

// request is one visit to a page, with the visitor's own copy of the data.
type request struct {
	*server
	*demo.Copy
	w http.ResponseWriter
	r *http.Request
}

// handler answers a request. db.ErrNotFound becomes the 404 page and any other error the 500 one.
type handler func(*request) error

func (s *server) withCopy(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(copyCookie)
		if err != nil {
			ui.Redirect(w, r, "/")
			return
		}
		mine, leave, ok := s.Pool.Enter(c.Value)
		if !ok {
			s.setCookie(w, copyCookie, "", -1)
			ui.Redirect(w, r, "/?expired=1")
			return
		}
		defer leave()
		q := &request{server: s, Copy: mine, w: w, r: r}
		if err := h(q); errors.Is(err, db.ErrNotFound) {
			q.notFound()
		} else if err != nil {
			slog.Error("request", "method", r.Method, "route", r.Pattern, "err", err)
			http.Error(w, "Algo deu errado. Tente de novo.", http.StatusInternalServerError)
		}
	}
}

// id reads an id from the path; a malformed one cannot exist.
func (q *request) id(name string) (string, error) {
	v := q.r.PathValue(name)
	if !cuid.Valid(v) {
		return "", db.ErrNotFound
	}
	return v, nil
}

func (q *request) trip() (trip.Trip, error) {
	id, err := q.id("id")
	if err != nil {
		return trip.Trip{}, err
	}
	return q.Trips.Get(q.r.Context(), id)
}

// entry reads the trip and one thing inside it (an item, an expense, a person).
func entry[T any](q *request, get func(tripID, id string) (T, error)) (trip.Trip, T, error) {
	var none T
	t, err := q.trip()
	if err != nil {
		return t, none, err
	}
	id, err := q.id("entry")
	if err != nil {
		return t, none, err
	}
	v, err := get(t.ID, id)
	return t, v, err
}

func (s *server) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode})
}

// clientIP is the address the reverse proxy saw: it appends to X-Forwarded-For, so only the last one can be trusted.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		if s.Secure {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// cached lets browsers keep a versioned file (see asset) forever.
func cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") { // no directory listing
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		next.ServeHTTP(w, r)
	})
}
