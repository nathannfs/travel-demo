// Package ui gathers the interface pieces every screen uses:
// modal, confirmation, floating notice and the choice between a full page and a fragment.
package ui

import (
	"net/http"
	"net/url"
)

// ModalTarget is the id of the fixed modal container in base.html.
const ModalTarget = "modal"

// InModal tells whether the request came from htmx asking for the screen inside the modal.
func InModal(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == ModalTarget
}

// FromHtmx tells whether the request came from htmx.
func FromHtmx(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// Modal describes the modal frame. The body comes from the screen's own "modal-body" block.
type Modal struct {
	Title string
	Size  string // "" (medium), "sm" or "lg"
	Fixed bool   // true: does not close on an outside click (confirmations)
	Data  any
}

// Confirmation is the single content of every delete.
type Confirmation struct {
	Title  string // "Apagar a viagem “Lisboa”?"
	Text   string // what goes away and cannot be undone
	Action string // URL of the POST that deletes
	Back   string // where Cancel leads without JavaScript
	Button string // button verb: "Apagar viagem"
}

const noticeCookie = "notice"

// Notify stores a short notice to show on the next screen (after a redirect).
func Notify(w http.ResponseWriter, text string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: noticeCookie, Value: url.QueryEscape(text), Path: "/", MaxAge: 60,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

// ReadNotice returns the pending notice and deletes it.
func ReadNotice(w http.ResponseWriter, r *http.Request, secure bool) string {
	c, err := r.Cookie(noticeCookie)
	if err != nil || c.Value == "" {
		return ""
	}
	http.SetCookie(w, &http.Cookie{Name: noticeCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
	t, err := url.QueryUnescape(c.Value)
	if err != nil {
		return ""
	}
	return t
}

// Redirect sends to the url: through htmx (HX-Redirect, full page) or with a 303.
func Redirect(w http.ResponseWriter, r *http.Request, destination string) {
	if FromHtmx(r) {
		w.Header().Set("HX-Redirect", destination)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}
