package ui

import (
	"errors"
	"html/template"
	"maps"
	"strconv"
	"strings"
	"unicode"
)

// Funcs returns the generic template functions, plus the app's own (which win on a name clash):
//
//	dict "K" v …        map for passing several values to a partial
//	modal t size fixed d  the frame of a modal (Modal)
//	plural n "voo" "voos" "1 voo", "2 voos" (thousands with a dot)
//	thousands n          7760 → "7.760"
//	initials "Ana Souza" "AS" (avatar)
//	inc i                i + 1
//	join list            "a, b"
func Funcs(app template.FuncMap) template.FuncMap {
	f := template.FuncMap{
		"dict": dict,
		"modal": func(title, size string, fixed bool, data any) Modal {
			return Modal{Title: title, Size: size, Fixed: fixed, Data: data}
		},
		"plural":    plural,
		"thousands": thousands,
		"initials":  initials,
		"inc":       func(i int) int { return i + 1 },
		"join":      func(l []string) string { return strings.Join(l, ", ") },
	}
	maps.Copy(f, app)
	return f
}

// thousands writes 7760 as "7.760".
func thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// plural picks the form by the number: plural 1 "voo" "voos" = "1 voo".
func plural(n int, one, multi string) string {
	if n == 1 {
		return "1 " + one
	}
	return thousands(n) + " " + multi
}

// dict builds a map from key, value pairs (to pass data to partials).
func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, errors.New("dict needs key, value pairs")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		k, ok := pairs[i].(string)
		if !ok {
			return nil, errors.New("dict key must be a string")
		}
		m[k] = pairs[i+1]
	}
	return m, nil
}

func initials(name string) string {
	var out []rune
	for _, part := range strings.Fields(name) {
		for _, r := range part {
			if unicode.IsLetter(r) {
				out = append(out, unicode.ToUpper(r))
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}
