package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInModal(t *testing.T) {
	r := httptest.NewRequest("GET", "/trips/new", nil)
	if InModal(r) {
		t.Fatal("without htmx it is not a modal")
	}
	r.Header.Set("HX-Request", "true")
	r.Header.Set("HX-Target", "conteudo")
	if InModal(r) {
		t.Fatal("htmx to another target is not a modal")
	}
	r.Header.Set("HX-Target", ModalTarget)
	if !InModal(r) {
		t.Fatal("htmx to the modal is a modal")
	}
}

func TestNoticeRoundTrip(t *testing.T) {
	w := httptest.NewRecorder()
	Notify(w, "Viagem “Lisboa” criada", true)
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	w2 := httptest.NewRecorder()
	if got := ReadNotice(w2, r, true); got != "Viagem “Lisboa” criada" {
		t.Fatalf("aviso: %q", got)
	}
	if c := w2.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Fatalf("notice was not cleared: %+v", c)
	}
	if got := ReadNotice(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), true); got != "" {
		t.Fatalf("no cookie: %q", got)
	}
}

func TestRedirect(t *testing.T) {
	w := httptest.NewRecorder()
	Redirect(w, httptest.NewRequest("POST", "/x", nil), "/trips")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/trips" {
		t.Fatalf("without htmx: %d %q", w.Code, w.Header().Get("Location"))
	}
	r := httptest.NewRequest("POST", "/x", nil)
	r.Header.Set("HX-Request", "true")
	w = httptest.NewRecorder()
	Redirect(w, r, "/trips")
	if w.Code != http.StatusNoContent || w.Header().Get("HX-Redirect") != "/trips" {
		t.Fatalf("htmx: %d %q", w.Code, w.Header().Get("HX-Redirect"))
	}
}
