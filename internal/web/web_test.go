package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nathannfs/travel-hub/internal/demo"
)

// visitor is a browser: it keeps cookies and never follows redirects by itself.
type visitor struct {
	t       *testing.T
	site    http.Handler
	cookies map[string]string
}

func newSite(t *testing.T) (http.Handler, *demo.Pool) {
	t.Helper()
	p, err := demo.NewPool(t.TempDir(), demo.Limits{Copies: 5, PerIP: 5, Idle: time.Hour, Evicting: time.Hour}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return New(Config{Pool: p, Now: time.Now, Secure: true}), p
}

func (v *visitor) do(method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	v.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	for k, c := range v.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: c})
	}
	w := httptest.NewRecorder()
	v.site.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(v.cookies, c.Name)
		} else {
			v.cookies[c.Name] = c.Value
		}
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			v.t.Errorf("cookie %s is not protected", c.Name)
		}
	}
	return w
}

func (v *visitor) get(path string) string {
	v.t.Helper()
	w := v.do("GET", path, nil)
	if w.Code != http.StatusOK {
		v.t.Fatalf("GET %s: %d", path, w.Code)
	}
	return w.Body.String()
}

// post expects the form to be accepted and returns where it leads.
func (v *visitor) post(path string, form url.Values) string {
	v.t.Helper()
	w := v.do("POST", path, form)
	if w.Code != http.StatusSeeOther {
		v.t.Fatalf("POST %s: %d\n%s", path, w.Code, w.Body)
	}
	return w.Header().Get("Location")
}

func enter(t *testing.T, site http.Handler) *visitor {
	v := &visitor{t: t, site: site, cookies: map[string]string{}}
	if to := v.post("/demo", nil); to != "/trips" {
		t.Fatal(to)
	}
	return v
}

// find returns the first group of the pattern in a page.
func find(t *testing.T, pattern, body string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("%s not found", pattern)
	}
	return m[1]
}

func TestOnlyTheButtonCreatesACopy(t *testing.T) {
	site, pool := newSite(t)
	v := &visitor{t: t, site: site, cookies: map[string]string{}}
	v.get("/")
	for _, path := range []string{"/trips", "/trips/new", "/nothing"} {
		if w := v.do("GET", path, nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
			t.Errorf("%s: %d %s", path, w.Code, w.Header().Get("Location"))
		}
	}
	if pool.Len() != 0 {
		t.Error("a visit without the button created a copy")
	}
	if w := v.do("POST", "/demo", nil, "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden || pool.Len() != 0 {
		t.Errorf("another site pressed the button: %d", w.Code)
	}
	v.cookies[copyCookie] = "guess"
	if w := v.do("GET", "/trips", nil); w.Header().Get("Location") != "/?expired=1" || v.cookies[copyCookie] != "" {
		t.Error("an unknown copy should lead back to the start")
	}
}

func TestEveryPageOfTheSample(t *testing.T) {
	site, _ := newSite(t)
	v := enter(t, site)
	base := find(t, `href="(/trips/[a-z0-9]{24})"`, v.get("/trips"))
	pages := []string{"/", "/reset", "/trips", "/trips/new", base, base + "/edit", base + "/delete", base + "/expenses", base + "/split",
		base + "/items/new", base + "/expenses/new", base + "/people/new"}
	for _, list := range []string{base, base + "/expenses", base + "/split"} {
		one := find(t, `href="([^"]+)/edit" data-modal aria-label`, v.get(list))
		pages = append(pages, one+"/edit", one+"/delete")
	}
	for _, path := range pages {
		body := v.get(path)
		if !strings.Contains(body, "</html>") || strings.Contains(body, "<no value>") || strings.Contains(body, "%!") {
			t.Errorf("%s: broken page", path)
		}
		if strings.Contains(body, "data-modal") && path != "/" {
			w := v.do("GET", path, nil, "HX-Request", "true", "HX-Target", "modal")
			if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "<html") {
				t.Errorf("%s in the modal: %d", path, w.Code)
			}
		}
	}
	for _, path := range []string{"/nothing", "/trips/x", "/trips/" + strings.Repeat("a", 24), base + "/items/" + strings.Repeat("a", 24) + "/edit"} {
		if w := v.do("GET", path, nil); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "Não encontrada") {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestATripFromStartToEnd(t *testing.T) {
	site, _ := newSite(t)
	v := enter(t, site)
	v.post("/trips", url.Values{"name": {"Recife <script>"}, "destinations": {"Recife, Olinda"}, "starts_on": {"10/03/2027"}, "ends_on": {"15/03/2027"}, "budget": {"1.000,00"}})
	list := v.get("/trips")
	if strings.Contains(list, "Recife <script>") {
		t.Error("what people type must be escaped")
	}
	base := find(t, `<a href="(/trips/[a-z0-9]{24})">Recife`, list)

	if body := v.get(base + "/expenses"); !strings.Contains(body, "Quem vai?") {
		t.Error("without people it should ask who is going")
	}
	for _, name := range []string{"Ana", "Bruno", "Carla"} {
		v.post(base+"/people", url.Values{"name": {name}})
	}
	if w := v.do("POST", base+"/people", url.Values{"name": {"Ana"}}); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Já tem alguém") {
		t.Errorf("repeated name: %d", w.Code)
	}

	v.post(base+"/items", url.Values{"kind": {"flight"}, "title": {"Voo"}, "start_day": {"10/03/2027"}, "start_hour": {"08:00"}, "start_tz": {"America/Sao_Paulo"}, "end_tz": {"America/Sao_Paulo"}})
	if !strings.Contains(v.get(base), "10/03 08:00") {
		t.Error("item missing from the timeline")
	}

	form := v.get(base + "/expenses/new")
	ids := regexp.MustCompile(`name="shared" value="([a-z0-9]{24})" checked`).FindAllStringSubmatch(form, -1)
	if len(ids) != 3 {
		t.Fatalf("everybody should start ticked: %d", len(ids))
	}
	everybody := []string{ids[0][1], ids[1][1], ids[2][1]}
	expense := url.Values{"day": {"11/03/2027"}, "description": {"Jantar"}, "category": {"food"}, "currency": {"EUR"}, "amount": {"100,00"}, "rate": {"6,12"}, "paid_by": {ids[0][1]}, "shared": everybody}
	v.post(base+"/expenses", expense)
	if body := v.get(base + "/expenses"); !strings.Contains(body, "R$ 612,00") || !strings.Contains(body, "Sobram R$ 388,00") {
		t.Error("totals")
	}
	if n := strings.Count(v.get(base+"/split"), "paga <strong>R$ 204,00</strong> para <strong>Ana</strong>"); n != 2 {
		t.Errorf("%d payments of 204", n)
	}

	expense.Set("rate", "1e999999999")
	w := v.do("POST", base+"/expenses", expense)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "cotação do dia") || !strings.Contains(w.Body.String(), `value="Jantar"`) {
		t.Errorf("a bad form should come back filled in: %d", w.Code)
	}

	v.post(base+"/people/"+ids[0][1]+"/delete", nil)
	if body := v.get(base + "/split"); !strings.Contains(body, "Tire ela dos gastos antes") || !strings.Contains(body, "Ana") {
		t.Error("somebody with expenses should stay")
	}
	if to := v.post(base+"/delete", nil); to != "/trips" || strings.Contains(v.get("/trips"), "Recife") {
		t.Error("trip not deleted")
	}
}

func TestVisitorsAreSeparate(t *testing.T) {
	site, _ := newSite(t)
	a, b := enter(t, site), enter(t, site)
	path := find(t, `href="(/trips/[a-z0-9]{24})"`, a.get("/trips"))
	if w := b.do("GET", path, nil); w.Code != http.StatusNotFound {
		t.Errorf("one visitor opened the trip of another: %d", w.Code)
	}
	a.post(path+"/delete", nil)
	old := a.cookies[copyCookie]
	a.post("/demo", nil)
	if a.cookies[copyCookie] == old || strings.Count(a.get("/trips"), "trip-card-head") != 2 {
		t.Error("starting over should bring the samples back")
	}
}

func TestThemeOnlyComesBackToThisSite(t *testing.T) {
	site, _ := newSite(t)
	v := &visitor{t: t, site: site, cookies: map[string]string{}}
	for back, want := range map[string]string{"/trips": "/trips", "//evil.example": "/", "https://evil.example": "/", `/\evil.example`: "/", "/\t/evil.example": "/", "": "/"} {
		if to := v.post("/theme", url.Values{"theme": {"dark"}, "back": {back}}); to != want {
			t.Errorf("%q → %q", back, to)
		}
	}
	if !strings.Contains(v.get("/"), `<html lang="pt-BR" class="dark">`) {
		t.Error("theme not kept")
	}
}

func TestStaticFiles(t *testing.T) {
	site, _ := newSite(t)
	v := &visitor{t: t, site: site, cookies: map[string]string{}}
	for _, m := range regexp.MustCompile(`(?:href|src)="(/static/[^"#]+)"`).FindAllStringSubmatch(v.get("/"), -1) {
		w := v.do("GET", m[1], nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d %q", m[1], w.Code, w.Header().Get("Cache-Control"))
		}
	}
	if w := v.do("GET", "/static/", nil); w.Code != http.StatusNotFound {
		t.Errorf("directory listing: %d", w.Code)
	}
	if w := v.do("GET", "/health", nil); w.Body.String() != "ok\n" || w.Header().Get("Content-Security-Policy") == "" {
		t.Error("health")
	}
}

func TestAddressComesFromTheProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	if got := clientIP(r); got != "2.2.2.2" { // the first one is whatever the visitor claims
		t.Error(got)
	}
}
