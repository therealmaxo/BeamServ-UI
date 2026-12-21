// Package form describes the settings of exchangeable parts, such as mod sources and
// notification channels. The website draws their forms from it without knowing the parts.
package form

import (
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Types of a Field.
const (
	Text     = "text"
	Password = "password" // never leaves the server again
	URL      = "url"
	Email    = "email"
	Number   = "number"
	Select   = "select"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Icon        string   `json:"icon"`
	Placeholder string   `json:"placeholder,omitempty"`
	Default     string   `json:"default,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Optional    bool     `json:"optional,omitempty"`
}

// Kind is what the website needs to know about an exchangeable part.
type Kind struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Icon    string   `json:"icon"`
	Summary string   `json:"summary"`
	Help    []string `json:"help"` // steps to set it up
	HelpURL string   `json:"helpUrl,omitempty"`
	Fields  []Field  `json:"fields"`
}

type Values map[string]string

// Error is a message for the user about one field.
type Error struct{ Field, Message string }

func (e Error) Error() string { return e.Field + ": " + e.Message }

// Merge checks input against the fields. A password left empty keeps its old value.
func Merge(fields []Field, input, old Values) (Values, error) {
	out := Values{}
	for _, f := range fields {
		v := strings.TrimSpace(input[f.Key])
		if v == "" && f.Type == Password {
			v = old[f.Key]
		}
		if v == "" {
			v = f.Default
		}
		if v == "" {
			if f.Optional {
				continue
			}
			return nil, Error{f.Label, "Missing"}
		}
		if len(v) > 2000 || strings.ContainsAny(v, "\r\n\x00") || !f.valid(v) {
			return nil, Error{f.Label, "Does not look right"}
		}
		out[f.Key] = v
	}
	return out, nil
}

func (f Field) valid(v string) bool {
	switch f.Type {
	case URL:
		u, err := url.Parse(v)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
	case Email:
		_, err := mail.ParseAddressList(v)
		return err == nil
	case Number:
		_, err := strconv.ParseUint(v, 10, 31)
		return err == nil
	case Select:
		return slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == v })
	}
	return true
}

// Public returns the values without passwords, and the keys of the passwords that are set.
func Public(fields []Field, v Values) (open Values, set []string) {
	open, set = Values{}, []string{}
	for _, f := range fields {
		switch {
		case v[f.Key] == "":
		case f.Type == Password:
			set = append(set, f.Key)
		default:
			open[f.Key] = v[f.Key]
		}
	}
	return open, set
}
