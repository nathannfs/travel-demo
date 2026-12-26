package ui

import (
	"net/http"
	"strings"

	"github.com/nathannfs/travel-hub/internal/br"
)

// Option is one choice of a list.
type Option struct{ Value, Label string }

// Form reads fields from a POST and collects the parse errors per field.
type Form struct {
	r      *http.Request
	Errors map[string]string
}

// ReadForm parses a POST of at most 64 KiB. On a bad body it answers 400 and returns false.
// Every data form goes through it; sign-in and password screens use their own smaller limits.
func ReadForm(w http.ResponseWriter, r *http.Request) (*Form, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return nil, false
	}
	return &Form{r: r, Errors: map[string]string{}}, true
}

// Values returns what came in the POST as typed, to draw the form again with its errors.
func (f *Form) Values() map[string]string {
	c := map[string]string{}
	for k, v := range f.r.PostForm {
		c[k] = strings.Join(v, ",")
	}
	return c
}

// Raw returns the value as it came (to show it back on screen when there is an error).
func (f *Form) Raw(name string) string { return f.r.PostFormValue(name) }

func (f *Form) Text(name string) string { return strings.TrimSpace(f.Raw(name)) }

// Money: empty = 0.
func (f *Form) Money(name string) int64 {
	if f.Text(name) == "" {
		return 0
	}
	c, err := br.ParseBRL(f.Text(name))
	if err != nil {
		f.Errors[name] = "Use um valor como 12.000 ou 12.000,50."
	}
	return c
}

// List splits by comma or line, without empty items (never nil).
func (f *Form) List(name string) []string {
	parts := strings.FieldsFunc(f.Raw(name), func(r rune) bool { return r == ',' || r == '\n' || r == ';' })
	out := []string{}
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Multi returns the values of the checkboxes that share a name.
func (f *Form) Multi(name string) []string {
	var out []string
	for _, v := range f.r.PostForm[name] {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// MergeErrors puts the validation errors where there is no parse error yet.
func MergeErrors(reading, validation map[string]string) map[string]string {
	for k, v := range validation {
		if _, already := reading[k]; !already {
			reading[k] = v
		}
	}
	return reading
}

// Field is what the field partials need to draw one control ("field", "select-field", "checks-field", "check-field").
type Field struct {
	Name, Label, Kind, Value, Error, Help, Suffix, Mode, Placeholder string
	Autocomplete                                                     string
	Required, Autofocus                                              bool
	Range, RangeRole                                                 string   // date pairs: "window", "start"/"end"
	Step                                                             int      // time picker minutes
	Mask                                                             string   // ui.Mask kind, applied while typing
	Options                                                          []Option // select and checkbox group
	All                                                              string   // select: label of the empty option
	Bare                                                             bool     // input without its label (table cells); Label becomes aria-label
	ID, Form, Class                                                  string   // optional: element id (default c-<name>), form="" owner, extra class on the wrapper
}

// Checked tells whether a checkbox group option is ticked (Value holds the ticked values, comma separated).
func (f Field) Checked(value string) bool {
	for _, x := range strings.Split(f.Value, ",") {
		if strings.TrimSpace(x) == value {
			return true
		}
	}
	return false
}

// FormScreen holds the values and errors of a form on screen.
type FormScreen struct {
	Fields map[string]string
	Errors map[string]string
}

func (t FormScreen) field(name, label, kind string, extras []string) Field {
	c := Field{Name: name, Label: label, Kind: kind, Value: t.Fields[name], Error: t.Errors[name]}
	switch kind {
	case "date": // dd/mm/aaaa typed or picked from the calendar (components.js)
		c.Mode, c.Autocomplete = "numeric", "off"
		if v, err := br.ParseDateInput(c.Value); err == nil {
			c.Value = v.BR()
		}
	case "time":
		c.Mode, c.Autocomplete, c.Step = "numeric", "off", 15
	}
	for _, e := range extras {
		k, v, _ := strings.Cut(e, "=")
		switch k {
		case "help":
			c.Help = v
		case "suffix":
			c.Suffix = v
		case "mode":
			c.Mode = v
		case "placeholder":
			c.Placeholder = v
		case "all":
			c.All = v
		case "mask": // money, decimal, integer, code3, codes (ui.Mask)
			c.Mask = v
			if c.Mode == "" {
				c.Mode = map[string]string{"money": "decimal", "decimal": "decimal", "integer": "numeric"}[v]
			}
			if v == "code3" || v == "codes" {
				c.Autocomplete = "off"
			}
		case "range": // range=window:start
			c.Range, c.RangeRole, _ = strings.Cut(v, ":")
		}
	}
	return c
}

// C builds a text-like field ("field" partial). kind: text, email, password, search, textarea, date, time.
// extras: "placeholder=…", "help=…", "suffix=…", "mode=numeric|decimal", "mask=…", "range=group:start|end".
func (t FormScreen) C(name, label, kind string, extras ...string) Field {
	return t.field(name, label, kind, extras)
}

// S builds a choice list ("select-field" partial). extras: "all=…" (empty option), "help=…".
func (t FormScreen) S(name, label string, options []Option, extras ...string) Field {
	c := t.field(name, label, "select", extras)
	c.Options = options
	return c
}

// Checks builds a group of checkboxes sharing one name ("checks-field" partial).
func (t FormScreen) Checks(name, legend string, options []Option, extras ...string) Field {
	c := t.field(name, legend, "checks", extras)
	c.Options = options
	return c
}

// Date reads dd/mm/aaaa (empty = zero date).
func (f *Form) Date(name string) br.Date {
	s := f.Text(name)
	if s == "" {
		return br.Date{}
	}
	d, err := br.ParseDateInput(s)
	if err != nil {
		f.Errors[name] = "Use uma data válida."
	}
	return d
}
