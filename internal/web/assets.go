package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/ui"
)

// asset is a file of the user interface. All of them are kept in memory, ready to be sent.
type asset struct {
	raw, zipped []byte
	kind, tag   string
}

// static serves the files below an address that changes with their content, such as /assets/1a2b3c/app.js.
// That way browsers can keep them forever and still never mix files of two versions.
type static struct {
	files  map[string]asset
	folder string
}

var assets = loadAssets(ui.Files())

// The types are listed here because Windows may know others.
var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".svg":         "image/svg+xml",
	".woff2":       "font/woff2",
	".webp":        "image/webp",
	".webmanifest": "application/manifest+json",
	".txt":         "text/plain; charset=utf-8",
}

func loadAssets(files fs.FS) static {
	s := static{files: map[string]asset{}}
	all := sha256.New()
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		fmt.Fprintf(all, "%s %d\n", name, len(raw))
		all.Write(raw)
		s.files[name] = newAsset(name, raw)
		return nil
	})
	if err != nil {
		panic(err) // the files are part of the program
	}
	s.folder = hex.EncodeToString(all.Sum(nil)[:6]) + "/"
	s.files["index.html"] = newAsset("index.html", s.startPage())
	return s
}

// startPage lists all modules in index.html. Otherwise the browser would find them one after the other.
func (s static) startPage() []byte {
	var links strings.Builder
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if path.Ext(name) == ".js" && name != "theme.js" && !strings.HasPrefix(name, "start/") {
			fmt.Fprintf(&links, "<link rel=\"modulepreload\" href=\"/assets/%s\">\n", name)
		}
	}
	page := strings.Replace(string(s.files["index.html"].raw), "<!-- modules -->\n", links.String(), 1)
	return []byte(strings.ReplaceAll(page, `"/assets/`, `"/assets/`+s.folder))
}

func newAsset(name string, raw []byte) asset {
	sum := sha256.Sum256(raw)
	a := asset{raw: raw, kind: contentTypes[path.Ext(name)], tag: hex.EncodeToString(sum[:10])}
	if !slices.Contains([]string{".woff2", ".webp"}, path.Ext(name)) { // these are compressed already
		var zipped bytes.Buffer
		z, _ := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
		z.Write(raw)
		z.Close()
		a.zipped = zipped.Bytes()
	}
	return a
}

// mapPictures lists the maps that have a picture in ui/static/maps.
func (s static) mapPictures() []string {
	names := []string{}
	for name := range s.files {
		if file, ok := strings.CutPrefix(name, "maps/"); ok && path.Ext(file) == ".webp" {
			names = append(names, strings.TrimSuffix(file, ".webp"))
		}
	}
	slices.Sort(names)
	return names
}

// find returns the file for an address. Pages of the website all start with index.html.
func (s static) find(address string) (a asset, forever, ok bool) {
	name, isAsset := strings.CutPrefix(address, "/assets/")
	if !isAsset {
		return s.files["index.html"], false, !strings.ContainsAny(address, `.\`)
	}
	name, forever = strings.CutPrefix(name, s.folder)
	a, ok = s.files[name]
	return a, forever, ok
}

func (s static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		refuse(w, refusal{405, "Invalid request"})
		return
	}
	if r.URL.Path == "/healthz" {
		reply(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	a, forever, ok := s.find(r.URL.Path)
	if !ok {
		refuse(w, errNotFound)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.kind)
	h.Set("ETag", `"`+a.tag+`"`)
	h.Set("Vary", "Accept-Encoding")
	h.Set("Cache-Control", "no-cache")
	if forever {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if strings.Contains(r.Header.Get("If-None-Match"), a.tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data := a.raw
	if a.zipped != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		data = a.zipped
	}
	if r.Method == http.MethodGet {
		w.Write(data)
	}
}
