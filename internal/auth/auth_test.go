package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func setUp(t *testing.T) (*Auth, *store.Site, *int) {
	t.Helper()
	db, err := store.OpenSite(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, a := range []store.Account{
		{Name: "Anna", Password: Hash("correct-password"), Active: true, Rights: map[string][]string{"one": {Sky}}},
		{Name: "Gone", Password: Hash("correct-password"), Active: false},
	} {
		if err := db.SaveAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	attacks := 0
	return New(db, func(string) { attacks++ }), db, &attacks
}

func TestRightsCountPerServer(t *testing.T) {
	a, _, _ := setUp(t)
	u, token, err := a.Login(SignIn{Name: "anna", Password: "correct-password", Stay: true})
	if err != nil {
		t.Fatal(err)
	}
	if !u.Can("one", Sky) || u.Can("one", Players) || u.Can("two", Sky) || u.Sees("two") {
		t.Fatal("wrong rights", u.Rights)
	}
	if a.Session(token) == nil || a.Session(token+"x") != nil {
		t.Fatal("wrong session")
	}
	if err := a.Logout(token); err != nil || a.Session(token) != nil {
		t.Fatal("still signed in", err)
	}
	if _, _, err := a.Login(SignIn{Name: "gone", Password: "correct-password", Stay: true}); err == nil {
		t.Fatal("a disabled account must not sign in")
	}
}

func TestNewPasswordEndsOtherSessions(t *testing.T) {
	a, _, _ := setUp(t)
	u, here, _ := a.Login(SignIn{Name: "anna", Password: "correct-password", Stay: true})
	_, there, _ := a.Login(SignIn{Name: "anna", Password: "correct-password", Stay: true})
	if err := a.ChangePassword(u, here, "wrong", "another-password"); err == nil {
		t.Fatal("the old password must be right")
	}
	if err := a.ChangePassword(u, here, "correct-password", "another-password"); err != nil {
		t.Fatal(err)
	}
	if a.Session(here) == nil || a.Session(there) != nil {
		t.Fatal("only the own session may stay")
	}
}

func TestGuessingDoesNotLockOutKnownDevices(t *testing.T) {
	a, _, attacks := setUp(t)
	device := a.DeviceCookie("Anna")
	var denied Denied
	for range freeAttempts {
		if _, _, err := a.Login(SignIn{Name: "anna", Password: "guess", Stay: true}); !errors.As(err, &denied) {
			t.Fatal(err)
		}
	}
	if *attacks != 1 {
		t.Fatal("one warning expected, got", *attacks)
	}
	if _, _, err := a.Login(SignIn{Name: "anna", Password: "correct-password", Stay: true}); err == nil {
		t.Fatal("strangers have to wait")
	}
	if _, _, err := a.Login(SignIn{Name: "anna", Password: "correct-password", Device: a.DeviceCookie("Somebody")}); err == nil {
		t.Fatal("the cookie of another account must not help")
	}
	if _, _, err := a.Login(SignIn{Name: "anna", Password: "correct-password", Device: device}); err != nil {
		t.Fatal("the known device must get in:", err)
	}
}

func TestDevicesCanBeSignedOutOneByOne(t *testing.T) {
	a, db, _ := setUp(t)
	u, here, _ := a.Login(SignIn{Name: "anna", Password: "correct-password", Stay: true, Browser: "Firefox/140.0 (Windows)"})
	_, there, _ := a.Login(SignIn{Name: "anna", Password: "correct-password"})
	devices, err := a.Devices(u, here)
	if err != nil || len(devices) != 2 {
		t.Fatal(devices, err)
	}
	for _, d := range devices {
		if d.Here != (d.App == "Firefox") || d.Here != d.Stays {
			t.Errorf("%+v", d)
		}
		if d.Here {
			continue
		}
		if a.LogoutDevice(&User{Kind: Web, ID: u.ID + 1}, d.ID); a.Session(there) == nil {
			t.Error("somebody else ended the session")
		}
		if a.LogoutDevice(u, d.ID); a.Session(there) != nil || a.Session(here) == nil {
			t.Error("the wrong session ended")
		}
	}
	_, brief, _ := a.Login(SignIn{Name: "anna", Password: "correct-password"})
	yesterday := time.Now().Add(-24 * time.Hour).Unix()
	for _, token := range []string{here, brief} {
		s, _ := db.Session(digest(token))
		db.RenewSession(s.Token, s.Finger, yesterday)
	}
	if a.Session(brief) != nil || a.Session(here) == nil {
		t.Error("only the session that stays may last a day")
	}
}
