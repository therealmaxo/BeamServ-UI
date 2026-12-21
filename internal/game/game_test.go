package game

import "testing"

func TestPick(t *testing.T) {
	names := []string{"BeamMP-Server.debian.12.arm64", "BeamMP-Server.debian.12.x86_64", "BeamMP-Server.debian.13.x86_64", "BeamMP-Server.exe", "BeamMP-Server.ubuntu.22.04.x86_64", "BeamMP-Server.ubuntu.24.04.x86_64", "debuginfo.debian.12.x86_64"}
	for _, c := range []struct{ os, arch, release, want string }{
		{"linux", "amd64", "ID=debian\nVERSION_ID=\"12\"\nVERSION_CODENAME=bookworm", "BeamMP-Server.debian.12.x86_64"},
		{"linux", "amd64", "ID=ubuntu\nVERSION_ID=\"24.04\"\nVERSION_CODENAME=noble\nUBUNTU_CODENAME=noble", "BeamMP-Server.ubuntu.24.04.x86_64"},
		{"linux", "amd64", "ID=ubuntu\nVERSION_ID=\"26.04\"", "BeamMP-Server.ubuntu.24.04.x86_64"},
		{"linux", "amd64", "ID=linuxmint\nVERSION_ID=\"22\"\nID_LIKE=\"ubuntu debian\"\nVERSION_CODENAME=xia\nUBUNTU_CODENAME=noble", "BeamMP-Server.ubuntu.24.04.x86_64"},
		{"linux", "arm64", "ID=debian\nVERSION_ID=\"13\"\nVERSION_CODENAME=trixie", "BeamMP-Server.debian.12.arm64"},
		{"linux", "amd64", "ID=debian\nVERSION_ID=\"11\"\nVERSION_CODENAME=bullseye", ""},
		{"linux", "amd64", "ID=alpine\nVERSION_ID=3.21", ""},
		{"windows", "amd64", "", "BeamMP-Server.exe"},
	} {
		if got, _ := pick(names, c.os, c.arch, c.release); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.os, c.release, got, c.want)
		}
	}
}

func TestBridgeVersion(t *testing.T) {
	if versionOf([]byte("local BRIDGE_VERSION = 3\n")) != 3 || versionOf(nil) != 0 {
		t.Error("wrong version")
	}
}
