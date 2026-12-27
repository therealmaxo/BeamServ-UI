package node

import (
	"net/http"
	"strings"
	"testing"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
)

func TestCode(t *testing.T) {
	i, err := LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code, err := i.Code("192.0.2.5:3011", "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := ParseCode(" " + code[:40] + "\n  " + code[40:] + "\r\n")
	if err != nil || a.Key != i.Key || a.Print != fingerprint(i.pair.Certificate[0]) || len(a.Addresses) != 1 || a.Addresses[0] != "192.0.2.5:3011" {
		t.Fatalf("%v %+v", err, a)
	}
	for _, wrong := range []string{"", "BSUI1-", code[:30], code[5:], strings.Replace(code, "BSUI1", "BSUI2", 1), code[:92], "http://192.0.2.5:3011"} {
		if _, err := ParseCode(wrong); err == nil {
			t.Errorf("%q was accepted", wrong)
		}
	}
}

func TestAddressFromOutside(t *testing.T) {
	i, err := LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for outside, want := range map[string]string{
		"192.0.2.9": "192.0.2.9:3011", "example.com:4000": "example.com:4000", "2001:db8::1": "[2001:db8::1]:3011", "[2001:db8::1]:5": "[2001:db8::1]:5",
	} {
		code, err := i.Code(":3011", outside)
		a, _ := ParseCode(code)
		if err != nil || len(a.Addresses) != 1 || a.Addresses[0] != want {
			t.Errorf("%s: %v %v", outside, a.Addresses, err)
		}
	}
	if _, err := i.Code(":3011", "https://example.com"); err == nil {
		t.Error("a link was accepted")
	}
}

func TestIdentityStays(t *testing.T) {
	dir := t.TempDir()
	if HasIdentity(dir) {
		t.Error("there is none yet")
	}
	first, err := LoadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadIdentity(dir)
	if err != nil || first.Key != second.Key || fingerprint(first.pair.Certificate[0]) != fingerprint(second.pair.Certificate[0]) {
		t.Error("another identity after a restart", err)
	}
}

func TestUserHeader(t *testing.T) {
	r, _ := http.NewRequest("GET", "/", nil)
	SetUser(r.Header, &auth.User{Kind: auth.Panel, ID: 7, Name: "Jörg\n%41", Rights: map[string][]string{"a": {auth.Sky}, "b": {auth.Stop}}}, "a")
	u := User(r, "a")
	if u == nil || u.Name != "Jörg\n%41" || u.ID != 7 || u.Owner || !u.Can("a", auth.Sky) || u.Can("a", auth.Stop) || u.Sees("b") {
		t.Fatalf("%+v", u)
	}
	r.Header.Del(userHeader)
	if User(r, "a") != nil {
		t.Error("a user without a header")
	}
}
