// Package i18n translates messages. The code contains all texts in English;
// ui/static/lang has a dictionary for each other language, which the website uses as well.
package i18n

import (
	"encoding/json"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/ui"
)

// English is the language of the texts in the code.
const English = "en"

type dictionary struct {
	words    map[string]string
	patterns []pattern
}

// pattern translates a message with values in it, such as "Answers with {x}".
type pattern struct {
	match  *regexp.Regexp
	target string
}

var dictionaries = load(ui.Files())

func load(files fs.FS) map[string]dictionary {
	found, err := fs.Glob(files, "lang/*.json")
	if err != nil {
		panic(err)
	}
	all := map[string]dictionary{}
	for _, file := range found {
		raw, err := fs.ReadFile(files, file)
		if err != nil {
			panic(err)
		}
		var content struct{ Words, Patterns map[string]string }
		if err := json.Unmarshal(raw, &content); err != nil {
			panic(file + ": " + err.Error())
		}
		d := dictionary{words: content.Words}
		for from, to := range content.Patterns {
			d.patterns = append(d.patterns, newPattern(from, to))
		}
		all[strings.TrimSuffix(path.Base(file), ".json")] = d
	}
	return all
}

var placeholder = regexp.MustCompile(`\\\{(\w+)\\\}`)

func newPattern(from, to string) pattern {
	expression := placeholder.ReplaceAllString(regexp.QuoteMeta(from), `(?P<$1>.+)`)
	target := regexp.MustCompile(`\{(\w+)\}`).ReplaceAllString(strings.ReplaceAll(to, "$", "$$"), `$${$1}`)
	return pattern{regexp.MustCompile("^" + expression + "$"), target}
}

// Languages lists the codes of all languages.
func Languages() []string {
	return append(slices.Sorted(maps.Keys(dictionaries)), English)
}

// Known tells whether there are texts in this language.
func Known(language string) bool {
	_, ok := dictionaries[language]
	return ok || language == English
}

// Text translates a message. Messages may be joined by " · " or ": ". Unknown ones stay as they are.
func Text(language, message string) string {
	d, ok := dictionaries[language]
	if !ok || message == "" {
		return message
	}
	if found, ok := d.words[message]; ok {
		return found
	}
	for _, p := range d.patterns {
		if p.match.MatchString(message) {
			return p.match.ReplaceAllString(message, p.target)
		}
	}
	for _, separator := range []string{" · ", ": "} {
		if before, after, ok := strings.Cut(message, separator); ok {
			return Text(language, before) + separator + Text(language, after)
		}
	}
	return message
}
