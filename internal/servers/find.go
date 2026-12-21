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

	"github.com/therealmaxo/BeamServ-UI/internal/config"
)

// Where Pterodactyl and Pelican keep the folders of their servers, each named after the long ID of its server.
// Wings can be set up to use another one, see wingsData.
var volumeRoots = []string{"/var/lib/pterodactyl/volumes", "/var/lib/pelican/volumes", "/srv/pterodactyl/volumes"}

var wingsConfigs = []string{"/etc/pterodactyl/config.yml", "/etc/pelican/config.yml"}

// Mounts that never hold a game server
var systemMounts = regexp.MustCompile(`^/(proc|sys|dev|run|boot|etc|tmp|var/lib/docker|snap)(/|$)`)

// Found is a folder that looks like the one of a game server.
type Found struct {
	Path    string `json:"path"`
	Mods    int    `json:"mods"`
	Sure    bool   `json:"sure"`              // it has the name of the server, or the panel shows the same files
	Problem string `json:"problem,omitempty"` // why it cannot be used as it is
}

// FindFolders looks for the folder of the server with this long ID. same tells whether a folder holds the
// same files that the panel shows; it may be nil.
func FindFolders(id string, same func(dir string) bool) []Found {
	var found []Found
	seen := map[string]bool{}
	visits := 0
	look := func(dir string) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || seen[real] {
			return
		}
		seen[real] = true
		named := id != "" && filepath.Base(dir) == id
		f := Found{Path: dir, Sure: named}
		switch f.Mods, err = countMods(dir); {
		case err == nil:
			f.Sure = f.Sure || same != nil && same(dir)
		case named && errors.Is(err, os.ErrPermission):
			f.Problem = "No permission to read the folder"
		default:
			return
		}
		found = append(found, f)
	}
	// Each root itself, its folders and the folders in those
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		look(dir)
		if depth == 0 || visits > 3000 {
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

// roots are the places worth a look: those of Pterodactyl and everything that is mounted, as in Docker.
func roots() []string {
	all := slices.Clone(volumeRoots)
	if data := wingsData(); data != "" {
		all = append([]string{data}, all...)
	}
	return append(all, mountPoints()...)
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
	return err == nil && info.IsDir()
}

// countMods reads the folder with the mods without writing anything, unlike CheckFolder.
func countMods(dir string) (int, error) {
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
	Path      string   `json:"path"`
	Up        string   `json:"up"`  // empty at the top
	Top       bool     `json:"top"` // there is nothing above, not even the drives of Windows
	Folders   []Folder `json:"folders"`
	Server    bool     `json:"server"` // this folder is the one of a server
	Mods      int      `json:"mods"`
	Problem   string   `json:"problem,omitempty"`
	Shortcuts []string `json:"shortcuts"`
	More      bool     `json:"more"` // there were too many to show them all
}

type Folder struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Server bool   `json:"server"`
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
	if l.Server = isServerFolder(dir); l.Server {
		if l.Mods, err = countMods(dir); err != nil {
			l.Problem = "No permission to read the folder"
		}
	}
	for _, e := range entries {
		if !isFolder(dir, e) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if len(l.Folders) == mostFolders {
			l.More = true
			break
		}
		path := filepath.Join(dir, e.Name())
		l.Folders = append(l.Folders, Folder{Name: e.Name(), Path: path, Server: isServerFolder(path)})
	}
	slices.SortFunc(l.Folders, func(a, b Folder) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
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

// shortcuts are the places where the folder of a server most likely is.
func shortcuts() []string {
	var places []string
	for _, root := range roots() {
		if info, err := os.Stat(root); err == nil && info.IsDir() && !slices.Contains(places, root) {
			places = append(places, root)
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
