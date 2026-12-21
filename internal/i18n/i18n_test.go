package i18n

import "testing"

func TestText(t *testing.T) {
	cases := map[string]string{
		"The server is off":                        "Server ist aus",
		"Answers with 503":                         "Antwortet mit 503",
		"New mod: pickup.zip":                      "Neuer Mod: pickup.zip",
		"Mod rejected: x.zip: No BeamNG mod found": "Mod abgelehnt: x.zip: Kein BeamNG-Mod gefunden",
		"Countdown · 5":                            "Countdown · 5",
		"something nobody has translated":          "something nobody has translated",
		"":                                         "",
	}
	for message, want := range cases {
		if got := Text("de", message); got != want {
			t.Errorf("Text(%q) = %q, want %q", message, got, want)
		}
		if got := Text(English, message); got != message {
			t.Errorf("English text changed: %q became %q", message, got)
		}
	}
}

func TestValuesAreNotExpanded(t *testing.T) {
	if got := Text("de", "$1 joins"); got != "$1 kommt rein" {
		t.Errorf("got %q", got)
	}
}

func TestKnown(t *testing.T) {
	if !Known("de") || !Known("en") || Known("xx") {
		t.Error("German and English are known, xx is not")
	}
}
