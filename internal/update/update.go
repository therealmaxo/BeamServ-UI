// Package update looks for new versions of BeamServ-UI and installs them.
package update

import (
	"bufio"
	"bytes"
	"cmp"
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

// get downloads something. progress may be nil.
func (s Source) get(ctx context.Context, address string, limit int64, progress func(part float64)) ([]byte, error) {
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
	body := io.LimitReader(res.Body, limit)
	if progress != nil && res.ContentLength > 0 {
		body = &counter{from: body, total: float64(res.ContentLength), progress: progress}
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, errors.New("The download broke off")
	}
	return raw, nil
}

// counter tells how much was read.
type counter struct {
	from        io.Reader
	read, total float64
	progress    func(part float64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.from.Read(p)
	c.read += float64(n)
	c.progress(min(c.read/c.total, 1))
	return n, err
}

// Latest returns the newest version, without a v in front.
func (s Source) Latest(ctx context.Context) (string, error) {
	raw, err := s.get(ctx, s.API, 4<<20, nil)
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

// AppName is how the app for Windows and Linux is called.
const AppName = "beamserv-ui-app"

// Program is what gets updated: the running one.
type Program struct {
	Name    string // beamserv-ui or AppName
	Version string
	DataDir string // only needed in a container, see container.go
}

// file is how the program for this system is called in a release.
func (p Program) file() string {
	name := p.Name + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// Load downloads one file of a version and compares its checksum. progress may be nil.
func (s Source) Load(ctx context.Context, version, file string, progress func(part float64)) ([]byte, error) {
	folder := s.Files + "/v" + version + "/"
	sums, err := s.get(ctx, folder+"SHA256SUMS", 1<<20, nil)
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
	program, err := s.get(ctx, folder+file, 300<<20, progress)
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
	if err := try(path+newSuffix, program); err != nil {
		return err
	}
	os.Remove(path + ".old")
	if err := os.Rename(path, path+".old"); err != nil { // Windows does not overwrite a running program
		return err
	}
	return os.Rename(path+newSuffix, path)
}

const newSuffix = ".new"

// try writes a program to path and finds out whether it starts. If not, nothing stays behind.
func try(path string, program []byte) error {
	if err := os.WriteFile(path, program, 0o755); err != nil {
		return err
	}
	out, err := exec.Command(path, "version").CombinedOutput()
	if err != nil {
		os.Remove(path)
		return errors.New("The new version does not start: " + cmp.Or(lastLine(out), err.Error()))
	}
	return nil
}

func lastLine(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1]
}

// Ways to get a new version, depending on how BeamServ-UI was installed.
const (
	BySelf    = "self"    // replaces its own file
	ByService = "service" // asks the service manager, as it may not write its own file
	ByDocker  = "docker"  // keeps it in the data folder, as the image stays as it is
	ByPackage = "package" // the package manager installs it after somebody entered the password
	ByHand    = "hand"    // somebody has to download it
)

func (p Program) Way() string {
	switch {
	case os.Getenv("BEAMSERV_DOCKER") != "":
		return ByDocker
	case os.Getenv("BEAMSERV_SERVICE") != "":
		return ByService
	case mayReplace():
		return BySelf
	case packageKind() != "":
		return ByPackage
	}
	return ByHand
}

var ErrNewest = errors.New("This is the newest version already")

// Update installs the newest version. It runs with the next start of the program.
func (p Program) Update(ctx context.Context, from Source, progress Progress) error {
	latest, err := from.Latest(ctx)
	if err != nil {
		return err
	}
	if !Newer(latest, p.Version) {
		return ErrNewest
	}
	way, file, kind := p.Way(), p.file(), ""
	if way == ByPackage {
		kind = packageKind()
		file += "." + kind
	}
	progress(downloading, 0)
	content, err := from.Load(ctx, latest, file, func(part float64) { progress(downloading, part*downloaded) })
	if err != nil {
		return err
	}
	switch way {
	case ByPackage:
		progress(confirming, downloaded)
		return installPackage(ctx, kind, content)
	case ByDocker:
		progress(installing, downloaded)
		return p.keep(latest, content)
	}
	progress(installing, downloaded)
	path, err := ownFile()
	if err != nil {
		return err
	}
	return Replace(path, content)
}

func ownFile() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// mayReplace tells whether this program may write next to its own file. After an installation from a package it may not.
func mayReplace() bool {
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
