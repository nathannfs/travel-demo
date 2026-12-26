package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/nathannfs/travel-hub/internal/demo"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

// homeData is the first page. It creates nothing, so robots passing by cost nothing.
type homeData struct{ Expired, Busy, Continue bool }

func (s *server) drawHome(w http.ResponseWriter, r *http.Request, status int, d homeData) {
	if err := s.rd.draw(w, r, status, "home", page{Title: "Travel Hub", Data: d}); err != nil {
		slog.Error("home", "err", err)
		http.Error(w, "Algo deu errado. Tente de novo.", http.StatusInternalServerError)
	}
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	d := homeData{Expired: r.URL.Query().Has("expired")}
	if c, err := r.Cookie(copyCookie); err == nil {
		if _, leave, ok := s.Pool.Enter(c.Value); ok {
			leave()
			d = homeData{Continue: true}
		}
	}
	s.drawHome(w, r, http.StatusOK, d)
}

// start gives the visitor a new copy, throwing away the one they had.
func (s *server) start(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(copyCookie); err == nil {
		s.Pool.Delete(c.Value)
	}
	id, err := s.Pool.Create(r.Context(), clientIP(r))
	if errors.Is(err, demo.ErrBusy) {
		s.drawHome(w, r, http.StatusServiceUnavailable, homeData{Busy: true})
		return
	}
	if err != nil {
		slog.Error("create copy", "err", err)
		http.Error(w, "Algo deu errado. Tente de novo.", http.StatusInternalServerError)
		return
	}
	s.setCookie(w, copyCookie, id, 0) // gone with the browser session
	ui.Redirect(w, r, "/trips")
}

func (q *request) confirmReset() error {
	return q.confirm(page{Active: "/reset", Breadcrumb: []crumb{{Label: "Recomeçar"}}, Subtitle: "Volta tudo ao exemplo"}, ui.Confirmation{
		Title: "Recomeçar a demonstração?", Text: "O que você mudou some e as viagens de exemplo voltam como estavam.",
		Action: "/demo", Back: "/trips", Button: "Recomeçar",
	})
}

func (s *server) theme(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	theme := r.PostFormValue("theme")
	if theme != "light" && theme != "dark" && theme != "system" {
		http.Error(w, "tema inválido", http.StatusBadRequest)
		return
	}
	s.setCookie(w, themeCookie, theme, 365*24*60*60)
	http.Redirect(w, r, localPath(r.PostFormValue("back")), http.StatusSeeOther)
}

// localPath only lets a path of this site through, so the form cannot send anybody to //evil.example.
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return "/"
	}
	return p
}
