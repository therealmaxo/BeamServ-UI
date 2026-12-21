package auth

import (
	"regexp"
	"strings"
)

// Device is one place where somebody is signed in.
type Device struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"` // computer | phone | tablet
	App    string `json:"app"`
	System string `json:"system"`
	Since  int64  `json:"since"`
	Seen   int64  `json:"seen"`
	Stays  bool   `json:"stays"`
	Here   bool   `json:"here"` // it is the one that asks
}

// AppMark is what the apps for Windows, Linux and Android add to the name of their browser.
const AppMark = "BeamServUI/"

// Browsers pretend to be each other, so the special ones come first.
var browsers = []struct{ mark, name string }{
	{AppMark, "BeamServ-UI"},
	{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
	{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
}

var systems = []struct{ mark, name, kind string }{
	{"iPhone", "iPhone", "phone"}, {"iPad", "iPad", "tablet"}, {"Android", "Android", "tablet"},
	{"Windows", "Windows", "computer"}, {"CrOS", "ChromeOS", "computer"}, {"Macintosh", "macOS", "computer"}, {"Linux", "Linux", "computer"},
}

var androidModel = regexp.MustCompile(`Android [\d.]+; ([^;)]+?)(?: Build/[^;)]*)?[;)]`)

// describe reads what a browser calls itself. Unknown parts stay empty.
func describe(browser string) Device {
	d := Device{Kind: "computer"}
	for _, b := range browsers {
		if strings.Contains(browser, b.mark) {
			d.App = b.name
			break
		}
	}
	for _, s := range systems {
		if strings.Contains(browser, s.mark) {
			d.System, d.Kind = s.name, s.kind
			break
		}
	}
	if d.System == "Android" {
		if strings.Contains(browser, "Mobile") {
			d.Kind = "phone"
		}
		if m := androidModel.FindStringSubmatch(browser); m != nil && m[1] != "K" { // Chrome calls every model K
			d.System = m[1]
		}
	}
	return d
}
