package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

type assetSet struct {
	versions map[string]string // "css/app.css" → short hash of the served content
	css      map[string][]byte // CSS as served: url(...) of other assets carry ?v=
}

// cssURL matches url("../fonts/inter.woff2") (quotes optional) inside a stylesheet.
var cssURL = regexp.MustCompile(`url\(\s*["']?([^"')?#]+)["']?\s*\)`)

var assets = sync.OnceValue(func() assetSet {
	s := assetSet{versions: map[string]string{}, css: map[string][]byte{}}
	hash := func(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:])[:10] }
	var sheets []string
	fs.WalkDir(static, "static", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		name := p[len("static/"):]
		if strings.HasSuffix(name, ".css") {
			sheets = append(sheets, name) // after the files they point to
			return nil
		}
		b, err := static.ReadFile(p)
		if err != nil {
			return err
		}
		s.versions[name] = hash(b)
		return nil
	})
	for _, name := range sheets {
		b, err := static.ReadFile("static/" + name)
		if err != nil {
			continue
		}
		dir := path.Dir(name)
		b = cssURL.ReplaceAllFunc(b, func(m []byte) []byte {
			ref := string(cssURL.FindSubmatch(m)[1])
			if v, ok := s.versions[path.Clean(path.Join(dir, ref))]; ok {
				return []byte(`url("` + ref + `?v=` + v + `")`)
			}
			return m
		})
		s.css[name] = b
		s.versions[name] = hash(b) // a new font version also changes the stylesheet's URL
	}
	return s
})

// assetVersions maps each embedded static file ("css/app.css") to a short hash of its content.
func assetVersions() map[string]string { return assets().versions }

// asset returns the versioned URL of a static file: "/static/css/app.css?v=<hash>".
// The hash changes with the content, so browsers never keep an old file after a deploy.
func asset(name string) string {
	if v, ok := assetVersions()[name]; ok {
		return "/static/" + name + "?v=" + v
	}
	return "/static/" + name
}

// serveCSS answers stylesheets with their asset URLs versioned; everything else goes to next.
func serveCSS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := assets().css[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(b))
			return
		}
		next.ServeHTTP(w, r)
	})
}
