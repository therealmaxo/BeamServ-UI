package form

import "testing"

var fields = []Field{
	{Key: "url", Label: "Address", Type: URL},
	{Key: "pass", Label: "Password", Type: Password},
	{Key: "port", Label: "Port", Type: Number, Default: "587"},
	{Key: "note", Label: "Note", Type: Text, Optional: true},
}

func TestPasswordsStayOnTheServer(t *testing.T) {
	v, err := Merge(fields, Values{"url": "https://example.com", "pass": "secret"}, nil)
	if err != nil || v["port"] != "587" {
		t.Fatal(v, err)
	}
	open, set := Public(fields, v)
	if open["pass"] != "" || len(set) != 1 || set[0] != "pass" {
		t.Fatal("the password must not be public")
	}
	v, err = Merge(fields, open, v)
	if err != nil || v["pass"] != "secret" {
		t.Fatal("saving again must keep the password", err)
	}
}

func TestMergeRefuses(t *testing.T) {
	for name, in := range map[string]Values{
		"missing":   {"pass": "x"},
		"no scheme": {"url": "example.com", "pass": "x"},
		"file url":  {"url": "file:///etc/passwd", "pass": "x"},
		"newline":   {"url": "https://example.com", "pass": "a\nb"},
		"number":    {"url": "https://example.com", "pass": "x", "port": "-1"},
	} {
		if _, err := Merge(fields, in, nil); err == nil {
			t.Error(name, "was accepted")
		}
	}
}
