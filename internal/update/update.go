// Package update looks for new versions of BeamServ-UI and installs them.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const Repository = "https://github.com/therealmaxo/BeamServ-UI"

// Source tells where releases are. Tests use another one.
type Source struct{ API, Files string }

var GitHub = Source{
	API:   "https://api.github.com/repos/therealmaxo/BeamServ-UI/releases/latest",
	Files: Repository + "/releases/download",
}

var web = &http.Client{Timeout: 10 * time.Minute}

func (s Source) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "BeamServ-UI")
	res, err := web.Do(req)
	if err != nil {
		return nil, errors.New("GitHub is not reachable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answers with %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return nil, errors.New("The download broke off")
	}
	return raw, nil
}

// Latest returns the newest version, without a v in front.
func (s Source) Latest(ctx context.Context) (string, error) {
	raw, err := s.get(ctx, s.API, 4<<20)
	if err != nil {
		return "", err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if json.Unmarshal(raw, &release) != nil || release.Tag == "" {
		return "", errors.New("GitHub sent an unreadable answer")
	}
	return strings.TrimPrefix(release.Tag, "v"), nil
}

// Newer compares versions such as 1.10.0 and 1.9.2. A development build is older than everything.
func Newer(a, b string) bool {
	x, okA := numbers(a)
	y, okB := numbers(b)
	return okA && (!okB || slices.Compare(x, y) > 0)
}

func numbers(version string) (list []int, ok bool) {
	version, _, _ = strings.Cut(version, "-")
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		list = append(list, n)
	}
	return list, true
}

// Program is what gets updated: the running one.
type Program struct {
	Name    string // beamserv-ui, or beamserv-ui-app with a window of its own
	Version string
}

// file is how the program for this system is called in a release.
func (p Program) file() string {
	name := p.Name + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// Load downloads one file of a version and compares its checksum.
func (s Source) Load(ctx context.Context, version, file string) ([]byte, error) {
	folder := s.Files + "/v" + version + "/"
	sums, err := s.get(ctx, folder+"SHA256SUMS", 1<<20)
	if err != nil {
		return nil, err
	}
	want := ""
	for lines := bufio.NewScanner(bytes.NewReader(sums)); lines.Scan(); {
		if sum, name, ok := strings.Cut(lines.Text(), "  "); ok && name == file {
			want = sum
		}
	}
	if want == "" {
		return nil, errors.New("There is no version for this system")
	}
	program, err := s.get(ctx, folder+file, 300<<20)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(program); hex.EncodeToString(sum[:]) != want {
		return nil, errors.New("The checksum is wrong")
	}
	return program, nil
}

// Replace swaps the program file. The old one stays next to it, in case the new one does not work.
func Replace(path string, program []byte) error {
	if err := os.WriteFile(path+".new", program, 0o755); err != nil {
		return err
	}
	if out, err := exec.Command(path+".new", "version").CombinedOutput(); err != nil {
		os.Remove(path + ".new")
		return fmt.Errorf("the new version does not start: %w %s", err, out)
	}
	os.Remove(path + ".old")
	if err := os.Rename(path, path+".old"); err != nil { // Windows does not overwrite a running program
		return err
	}
	return os.Rename(path+".new", path)
}

// Update replaces the running program if there is something newer. It returns the installed version, or nothing.
func (p Program) Update(ctx context.Context, from Source) (installed string, err error) {
	latest, err := from.Latest(ctx)
	if err != nil || !Newer(latest, p.Version) {
		return "", err
	}
	path, err := ownFile()
	if err != nil {
		return "", err
	}
	program, err := from.Load(ctx, latest, p.file())
	if err != nil {
		return "", err
	}
	return latest, Replace(path, program)
}

func ownFile() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// MayReplace tells whether this program may write next to its own file. After an installation from a package it may not.
func MayReplace() bool {
	path, err := ownFile()
	if err != nil {
		return false
	}
	probe, err := os.CreateTemp(filepath.Dir(path), ".beamserv-ui-*")
	if err != nil {
		return false
	}
	probe.Close()
	return os.Remove(probe.Name()) == nil
}
