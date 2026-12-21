package auth

import "testing"

func TestDescribesDevices(t *testing.T) {
	for browser, want := range map[string]Device{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":                                            {App: "Edge", System: "Windows", Kind: "computer"},
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                                                                   {App: "Firefox", System: "Linux", Kind: "computer"},
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36":                                                          {App: "Chrome", System: "Android", Kind: "phone"},
		"Mozilla/5.0 (Linux; Android 15; Pixel 8 Build/AP4A.250105.002; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/131.0 Mobile Safari/537.36 BeamServUI/1.2.0": {App: "BeamServ-UI", System: "Pixel 8", Kind: "phone"},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1":                                  {App: "Safari", System: "iPhone", Kind: "phone"},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15":                                                    {App: "Safari", System: "macOS", Kind: "computer"},
		"curl/8.5.0": {Kind: "computer"},
		"":           {Kind: "computer"},
	} {
		if got := describe(browser); got != want {
			t.Errorf("%s\ngot  %+v\nwant %+v", browser, got, want)
		}
	}
}
