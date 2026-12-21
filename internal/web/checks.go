package web

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// refusal is an error that the user gets to read.
type refusal struct {
	status  int
	message string
}

func (r refusal) Error() string { return r.message }

func invalid(message string) error { return refusal{400, message} }

// check tells whether one value from the browser is fine and returns it the way it is used from then on.
type check func(any) (any, error)

var (
	playerName = regexp.MustCompile(`^[A-Za-z0-9_\-. ]{1,40}$`)
	onlyDigits = regexp.MustCompile(`^[0-9.]+$`)
	control    = regexp.MustCompile(`[\x00-\x1f\x7f]`)
	plainWord  = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,40}$`)
	partName   = regexp.MustCompile(`^[A-Za-z0-9_\-. ]{1,80}$`)
	mapFile    = regexp.MustCompile(`^/levels/[A-Za-z0-9_\-]{1,80}/info\.json$`)
)

// asText writes numbers without an exponent.
func asText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// cleanName accepts names of players and accounts. They become file names on the game server.
func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !playerName.MatchString(s) || strings.Contains(s, "..") || onlyDigits.MatchString(s) {
		return "", invalid("Invalid name")
	}
	return s, nil
}

func cleanText(s string, length int) (string, error) {
	s = strings.TrimSpace(control.ReplaceAllString(strings.ToValidUTF8(s, ""), " "))
	if utf8.RuneCountInString(s) > length {
		return "", invalid("The text is too long")
	}
	return s, nil
}

const textLength = 300

func name(v any) (any, error) { return cleanName(asText(v)) }
func text(v any) (any, error) { return cleanText(asText(v), textLength) }

func someText(v any) (any, error) {
	s, err := cleanText(asText(v), textLength)
	if err == nil && s == "" {
		err = invalid("The text is missing")
	}
	return s, err
}

func number(low, high float64) check {
	return func(v any) (any, error) {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || f < low || f > high {
			return nil, invalid("Invalid number")
		}
		return f, nil
	}
}

func integer(low, high float64) check {
	inRange := number(low, high)
	return func(v any) (any, error) {
		f, err := inRange(v)
		if err != nil || f.(float64) != math.Trunc(f.(float64)) {
			return nil, invalid("Invalid number")
		}
		return int64(f.(float64)), nil
	}
}

func boolean(v any) (any, error) {
	if _, ok := v.(bool); !ok {
		return nil, invalid("Invalid value")
	}
	return v, nil
}

func oneOf(allowed ...string) check {
	return func(v any) (any, error) {
		if s, ok := v.(string); ok && slices.Contains(allowed, s) {
			return s, nil
		}
		return nil, invalid("Invalid value")
	}
}

func matching(pattern *regexp.Regexp, message string) check {
	return func(v any) (any, error) {
		if s := asText(v); pattern.MatchString(s) {
			return s, nil
		}
		return nil, invalid(message)
	}
}

// inQuotes is for functions of CEI that want a number as text.
func inQuotes(c check) check {
	return func(v any) (any, error) {
		clean, err := c(v)
		if err != nil {
			return nil, err
		}
		return fmt.Sprint(clean), nil
	}
}

var (
	word       = matching(plainWord, "Only letters, digits, _ and -")
	part       = matching(partName, "Invalid name")
	level      = integer(0, 1000)
	interfaces = integer(0, 4) // levels of the CEI window
	playerID   = integer(0, 10000)
)

func group(v any) (any, error) {
	if v == "none" {
		return v, nil
	}
	clean, err := word(strings.TrimPrefix(asText(v), "group:"))
	if err != nil {
		return nil, err
	}
	return "group:" + clean.(string), nil
}
