package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const beammpReleases = "https://api.github.com/repos/BeamMP/BeamMP-Server/releases/latest"

// Binary is the file name of the BeamMP server.
func Binary() string {
	if runtime.GOOS == "windows" {
		return "BeamMP-Server.exe"
	}
	return "BeamMP-Server"
}

var osField = regexp.MustCompile(`(?m)^([A-Z_]+)="?([^"\n]*)"?$`)

// distribution reads /etc/os-release, such as debian 12. Relatives like Linux Mint count as what they are based on.
func distribution(release string) (name string, version float64) {
	field := map[string]string{}
	for _, m := range osField.FindAllStringSubmatch(release, -1) {
		field[m[1]] = m[2]
	}
	ubuntu := map[string]float64{"jammy": 22.04, "noble": 24.04}
	debian := map[string]float64{"bookworm": 12, "trixie": 13}
	if v, ok := ubuntu[field["UBUNTU_CODENAME"]]; ok {
		return "ubuntu", v
	}
	if v, ok := debian[field["VERSION_CODENAME"]]; ok && field["ID"] != "ubuntu" {
		return "debian", v
	}
	version, _ = strconv.ParseFloat(field["VERSION_ID"], 64)
	return field["ID"], version
}

// pick finds the file that fits this system. A newer system takes the next older one.
func pick(files []string, goos, arch, release string) (string, error) {
	if goos == "windows" {
		for _, file := range files {
			if file == "BeamMP-Server.exe" {
				return file, nil
			}
		}
		return "", errors.New("BeamMP currently offers no version for Windows")
	}
	arch = map[string]string{"amd64": "x86_64", "arm64": "arm64"}[arch]
	distro, have := distribution(release)
	best, bestVersion := "", 0.0
	for _, file := range files {
		rest, ok := strings.CutPrefix(file, "BeamMP-Server."+distro+".")
		if !ok || distro == "" || arch == "" || !strings.HasSuffix(rest, "."+arch) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(rest, "."+arch), 64)
		if err == nil && v <= have && v > bestVersion {
			best, bestVersion = file, v
		}
	}
	if best == "" {
		return "", errors.New("BeamMP offers no server for this system. Debian 12, Ubuntu 22.04 and newer and Windows work")
	}
	return best, nil
}

func pickHere(files []string) (string, error) {
	release, _ := os.ReadFile("/etc/os-release")
	return pick(files, runtime.GOOS, runtime.GOARCH, string(release))
}

// Supported tells whether a BeamMP server can run on this system at all.
func Supported() error {
	_, err := pickHere([]string{
		"BeamMP-Server.exe", "BeamMP-Server.debian.12.x86_64", "BeamMP-Server.debian.12.arm64",
		"BeamMP-Server.ubuntu.22.04.x86_64", "BeamMP-Server.ubuntu.22.04.arm64",
	})
	return err
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func latestRelease(ctx context.Context) (r release, err error) {
	raw, err := fetch(ctx, beammpReleases, 4<<20, func(float64) {})
	if err != nil {
		return r, err
	}
	if json.Unmarshal(raw, &r) != nil {
		return r, errors.New("GitHub sent an unreadable answer")
	}
	return r, nil
}

// LatestVersion is the newest version of the BeamMP server.
func LatestVersion(ctx context.Context) (string, error) {
	r, err := latestRelease(ctx)
	return strings.TrimPrefix(r.Tag, "v"), err
}

// InstallServer puts the newest BeamMP server into the folder. A running one uses it from its next start.
func InstallServer(ctx context.Context, dir string, progress Progress) error {
	progress("BeamMP-Server", 0)
	latest, err := latestRelease(ctx)
	if err != nil {
		return err
	}
	var files []string
	for _, a := range latest.Assets {
		files = append(files, a.Name)
	}
	file, err := pickHere(files)
	if err != nil {
		return err
	}
	for _, a := range latest.Assets {
		if a.Name != file {
			continue
		}
		program, err := download{"BeamMP-Server", a.URL, strings.TrimPrefix(a.Digest, "sha256:")}.load(ctx, progress)
		if err != nil {
			return err
		}
		return replaceProgram(filepath.Join(dir, Binary()), program)
	}
	return nil
}

// replaceProgram moves the old file aside first, as Windows does not overwrite a running program.
func replaceProgram(path string, program []byte) error {
	if err := os.WriteFile(path+".new", program, 0o755); err != nil {
		return errors.New("The server folder is not writable")
	}
	os.Remove(path + ".old")
	os.Rename(path, path+".old")
	return os.Rename(path+".new", path)
}

var (
	missingLibrary = regexp.MustCompile(`loading shared libraries: (\S+?):`)
	versionNumber  = regexp.MustCompile(`\d+\.\d+\.\d+`)
)

// InstalledVersion starts the BeamMP server just to ask for its version. This also shows whether it runs here.
func InstalledVersion(ctx context.Context, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	program, err := filepath.Abs(filepath.Join(dir, Binary()))
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, program, "--version")
	cmd.Dir = dir
	withoutWindow(cmd)
	out, err := cmd.CombinedOutput()
	if m := missingLibrary.FindSubmatch(out); m != nil {
		return "", fmt.Errorf("The system lacks %s (Debian and Ubuntu: apt install liblua5.3-0)", m[1])
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return "", errors.New("The BeamMP server does not start here")
	}
	return string(versionNumber.Find(out)), nil
}
