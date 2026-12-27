package servers

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/config"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

// Where Pterodactyl and Pelican keep the folders of their servers, each named after the long ID of its server.
// Wings can be set up to use another one, see wingsData.
var volumeRoots = []string{"/var/lib/pterodactyl/volumes", "/var/lib/pelican/volumes", "/srv/pterodactyl/volumes"}

var wingsConfigs = []string{"/etc/pterodactyl/config.yml", "/etc/pelican/config.yml"}

// Mounts that never hold a game server
var systemMounts = regexp.MustCompile(`^/(proc|sys|dev|run|boot|etc|tmp|var/lib/docker|snap)(/|$)`)

// Panels name the folders of their servers like this
var longID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Found is a folder that looks like the one of a game server.
type Found struct {
	Path    string `json:"path"`
	Name    string `json:"name"` // of the server, from its settings
	Mods    int    `json:"mods"`
	Sure    bool   `json:"sure"`              // it has the name of the server, or the panel shows the same files
	Problem string `json:"problem,omitempty"` // why it cannot be used as it is
	Used    string `json:"used,omitempty"`    // name of the managed server it belongs to already
}

const (
	longestSearch = 6 * time.Second // network drives can be slow
	longestWalk   = 12 * time.Second
)

// FindFolders looks for the folder of the server with this long ID. same tells whether a folder holds the
// same files that the panel shows; it may be nil.
func FindFolders(id string, same func(dir string) bool) []Found {
	var found []Found
	seen := map[string]bool{}
	hasID := false // the folder with the name of the server was found
	visits, end := 0, time.Now().Add(longestSearch)
	look := func(dir string) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || seen[real] {
			return
		}
		seen[real] = true
		named := id != "" && filepath.Base(dir) == id
		hasID = hasID || named
		f := Found{Path: dir, Sure: named}
		switch f.Mods, err = countMods(dir); {
		case err == nil:
			// The name says more than the files: new servers all look the same
			f.Sure = named || !hasID && !longID.MatchString(filepath.Base(dir)) && same != nil && same(dir)
		case named && errors.Is(err, os.ErrPermission):
			f.Problem = "No permission to read the folder"
		default:
			return
		}
		f.Name = nameIn(dir)
		found = append(found, f)
	}
	// Each root itself, its folders and the folders in those
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		look(dir)
		if depth == 0 || visits > 3000 || time.Now().After(end) {
			return
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			visits++
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				walk(filepath.Join(dir, e.Name()), depth-1)
			}
		}
	}
	for _, root := range roots() {
		if id != "" {
			look(filepath.Join(root, id))
		}
	}
	for _, root := range roots() {
		walk(root, 2)
	}
	if !slices.ContainsFunc(found, func(f Found) bool { return f.Sure }) {
		everywhere(wholeMachine(), id, look)
	}
	slices.SortStableFunc(found, func(a, b Found) int {
		switch {
		case a.Sure == b.Sure:
			return 0
		case a.Sure:
			return -1
		}
		return 1
	})
	return found
}

// Folders of the system, of programs and of browsers. No game server is in there, but a lot of other files.
var (
	systemFolders = regexp.MustCompile(`^/(proc|sys|dev|run|boot|etc|bin|sbin|lib\w*|usr|snap|lost\+found|var/(lib/(docker|containerd|snapd|apt|dpkg)|cache|log))$|^(?i:[a-z]:\\(windows|\$.*|recovery|system volume information|programdata\\(microsoft|packages?.*)))$`)
	otherFolders  = regexp.MustCompile(`^(?i:\..*|node_modules|appdata|steamapps|overlay2|__pycache__)$`)
)

func wholeMachine() []string {
	if runtime.GOOS != "windows" {
		return []string{"/", "/run/media"}
	}
	var all []string
	for _, drive := range drives() {
		all = append(all, drive.Path)
	}
	return all
}

// everywhere goes through all folders below the given ones, first those at the top. It gives everything
// to look that could be a game server.
func everywhere(folders []string, id string, look func(dir string)) {
	end := time.Now().Add(longestWalk)
	for len(folders) > 0 && time.Now().Before(end) {
		dir := folders[0]
		folders = folders[1:]
		entries, err := os.ReadDir(dir)
		if id != "" && filepath.Base(dir) == id {
			look(dir)
			return
		}
		if err != nil {
			continue
		}
		if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "Resources" || e.Name() == game.ConfigFile }) && isServerFolder(dir) {
			look(dir)
			continue
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			if e.IsDir() && !otherFolders.MatchString(e.Name()) && !systemFolders.MatchString(path) {
				folders = append(folders, path)
			}
		}
	}
}

var (
	nameSetting = regexp.MustCompile(`(?m)^\s*Name\s*=\s*"((?:[^"\\]|\\.)*)"`)
	nameColours = regexp.MustCompile(`\^[0-9a-fl-pr]`)
)

// nameIn reads how a server is called, as its folder often only has a long ID.
func nameIn(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, game.ConfigFile))
	if err != nil {
		return ""
	}
	m := nameSetting.FindSubmatch(raw)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(nameColours.ReplaceAllString(strings.ReplaceAll(string(m[1]), `\"`, `"`), ""))
}

// ServerFolder turns what somebody chose into the folder of the server, if they are close to it: one
// with the servers of the panel, or one inside of the server.
func ServerFolder(dir, id string) string {
	dir = filepath.Clean(dir)
	if isServerFolder(dir) {
		return dir
	}
	if id != "" {
		if inner := filepath.Join(dir, id); isServerFolder(inner) {
			return inner
		}
	}
	for up, i := filepath.Dir(dir), 0; i < 2 && up != filepath.Dir(up); up, i = filepath.Dir(up), i+1 {
		if isServerFolder(up) {
			return up
		}
	}
	return dir
}

// panelRoots are the places where a panel keeps its servers.
func panelRoots() []string {
	all := slices.Clone(volumeRoots)
	if data := wingsData(); data != "" && !slices.Contains(all, data) {
		all = append([]string{data}, all...)
	}
	return all
}

// roots are the places worth a look: those of a panel and everything that is mounted, as in Docker.
// On Windows the latter are all drives but the one of Windows itself, among them connected network drives.
func roots() []string {
	if runtime.GOOS == "windows" {
		system := strings.ToUpper(os.Getenv("SYSTEMDRIVE")) + `\`
		all := panelRoots()
		for _, drive := range drives() {
			if drive.Path != system {
				all = append(all, drive.Path)
			}
		}
		return all
	}
	return append(panelRoots(), mountPoints()...)
}

// Locked lists the folders between the root and the servers of the panel that this program may not open.
// Wings creates them for root only.
func Locked() []string {
	var locked []string
	for _, root := range panelRoots() {
		for dir := root; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if _, err := os.ReadDir(dir); errors.Is(err, os.ErrPermission) && !slices.Contains(locked, dir) {
				locked = append(locked, dir)
			}
		}
	}
	slices.Sort(locked)
	return locked
}

// wingsData reads the folder for servers from the settings of Wings, if they can be read.
func wingsData() string {
	for _, file := range wingsConfigs {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if m := regexp.MustCompile(`(?m)^\s+data:\s*['"]?(/[^'"\s]+)`).FindSubmatch(raw); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// mountPoints lists what is mounted, without the system. In Docker these are the volumes of the container.
func mountPoints() []string {
	if runtime.GOOS != "linux" {
		return nil
	}
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	defer file.Close()
	var points []string
	for lines := bufio.NewScanner(file); lines.Scan(); {
		fields := strings.Fields(lines.Text())
		if len(fields) < 5 {
			continue
		}
		point := strings.ReplaceAll(fields[4], `\040`, " ")
		if point != "/" && !systemMounts.MatchString(point) && !slices.Contains(points, point) {
			points = append(points, point)
		}
	}
	return points
}

func isServerFolder(dir string) bool {
	info, err := os.Stat(config.Server{Dir: dir}.ModDir())
	return err == nil && info.IsDir() || isFresh(dir)
}

// isFresh tells whether this is the folder of a server that never ran, so that there is no folder for mods yet.
func isFresh(dir string) bool {
	if _, err := os.Stat(config.Server{Dir: dir}.ModDir()); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, game.ConfigFile))
	return err == nil
}

// countMods reads the folder with the mods without writing anything, unlike CheckFolder.
func countMods(dir string) (int, error) {
	if isFresh(dir) {
		return 0, nil
	}
	entries, err := os.ReadDir(config.Server{Dir: dir}.ModDir())
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".zip") {
			n++
		}
	}
	return n, err
}

// ---------------------------------------------------------------- Choosing a folder by hand

// Listing is what a folder holds, as far as it matters for finding a server.
type Listing struct {
	Path      string     `json:"path"`
	Up        string     `json:"up"`  // empty at the top
	Top       bool       `json:"top"` // there is nothing above, not even the drives of Windows
	Folders   []Folder   `json:"folders"`
	Server    string     `json:"server"` // folder of the server that this folder is or belongs to
	Title     string     `json:"title"`  // name of that server
	Mods      int        `json:"mods"`
	Problem   string     `json:"problem,omitempty"`
	Shortcuts []Shortcut `json:"shortcuts"`
	More      bool       `json:"more"` // there were too many to show them all
}

// Shortcut is a place where the folder of a server most likely is.
type Shortcut struct {
	Path  string `json:"path"`
	Panel bool   `json:"panel"` // Pterodactyl keeps its servers there
}

type Folder struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Server bool   `json:"server"`
	Title  string `json:"title,omitempty"` // name of the server
}

const mostFolders = 400

// Browse lists the folders in dir. Empty means the top: / or the drives of Windows.
func Browse(dir string) (Listing, error) {
	l := Listing{Shortcuts: shortcuts()}
	if dir == "" {
		dir = "/"
		if runtime.GOOS == "windows" {
			l.Folders = drives()
			return l, nil
		}
	}
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return l, errors.New("Enter the full path of the folder")
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrPermission) {
		return l, errors.New("No permission to read the folder")
	}
	if err != nil {
		return l, errors.New("The folder does not exist")
	}
	l.Path = dir
	if up := filepath.Dir(dir); up != dir {
		l.Up = up
	}
	l.Top = l.Up == "" && runtime.GOOS != "windows"
	if server := ServerFolder(dir, ""); isServerFolder(server) {
		l.Server, l.Title = server, nameIn(server)
		if l.Mods, err = countMods(server); err != nil {
			l.Problem = "No permission to read the folder"
		}
	}
	for _, e := range entries {
		if !isFolder(dir, e) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if path := filepath.Join(dir, e.Name()); path != "/run" && systemFolders.MatchString(path) {
			continue // nobody has a game server in there. Drives can be in /run/media
		}
		if len(l.Folders) == mostFolders {
			l.More = true
			break
		}
		path := filepath.Join(dir, e.Name())
		folder := Folder{Name: e.Name(), Path: path, Server: isServerFolder(path)}
		if folder.Server {
			folder.Title = nameIn(path)
		}
		l.Folders = append(l.Folders, folder)
	}
	slices.SortFunc(l.Folders, func(a, b Folder) int { // game servers first
		if a.Server != b.Server {
			if a.Server {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title+a.Name), strings.ToLower(b.Title+b.Name))
	})
	return l, nil
}

// isFolder also follows links to folders.
func isFolder(dir string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&os.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}

func shortcuts() []Shortcut {
	places, panel := []Shortcut{}, panelRoots()
	for _, root := range roots() {
		isKnown := slices.ContainsFunc(places, func(s Shortcut) bool { return s.Path == root })
		if info, err := os.Stat(root); err == nil && info.IsDir() && !isKnown {
			places = append(places, Shortcut{root, slices.Contains(panel, root)})
		}
	}
	return places
}

func drives() []Folder {
	var all []Folder
	for letter := 'C'; letter <= 'Z'; letter++ {
		if _, err := os.Stat(string(letter) + `:\`); err == nil {
			all = append(all, Folder{Name: string(letter) + `:\`, Path: string(letter) + `:\`})
		}
	}
	return all
}
