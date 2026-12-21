package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/webdav"
)

// cloudDir is the one folder that all providers show.
const cloudDir = "/data/cloud"

const (
	oneDriveLink  = "https://1drv.ms/f/playground"
	googleLink    = "https://drive.google.com/drive/folders/playground-mods"
	dropboxLink   = "https://www.dropbox.com/scl/fo/playground"
	nextcloudLink = "https://cloud.example/s/playground"
	webDAVLink    = "https://dav.example/mods"
)

type cloud struct{ away atomic.Bool }

func newCloud() *cloud { return &cloud{} }

// online turns a provider off while the cloud is away.
func (c *cloud) online(provider http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.away.Load() {
			http.Error(w, "the cloud is away", http.StatusServiceUnavailable)
			return
		}
		provider.ServeHTTP(w, r)
	})
}

// Files get an ID from their path, as the providers have IDs of their own.
func idOf(path string) string { return "id-" + base64.RawURLEncoding.EncodeToString([]byte(path)) }

func pathOf(id string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(id, "id-"))
	path := string(raw)
	return path, err == nil && (path == "" || filepath.IsLocal(path))
}

func serveFile(w http.ResponseWriter, r *http.Request, path string) {
	file, err := os.Open(filepath.Join(cloudDir, path))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	http.ServeContent(w, r, "", time.Time{}, file)
}

// children calls add for everything in a folder.
func children(path string, add func(path string, f fs.FileInfo)) error {
	entries, err := os.ReadDir(filepath.Join(cloudDir, path))
	for _, e := range entries {
		if f, err := e.Info(); err == nil {
			add(filepath.Join(path, e.Name()), f)
		}
	}
	return err
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

type object = map[string]any

// ---------------------------------------------------------------- OneDrive

func (c *cloud) oneDrive() http.Handler {
	const api, drive = "/_api/v2.0", "playground"
	item := func(path string, f fs.FileInfo) object {
		o := object{"id": idOf(path), "name": f.Name(), "size": f.Size(), "lastModifiedDateTime": f.ModTime().UTC().Format(time.RFC3339), "cTag": fmt.Sprint(f.ModTime().UnixNano()), "parentReference": object{"driveId": drive}}
		if f.IsDir() {
			o["folder"] = object{}
		} else {
			o["file"] = object{}
			o["@content.downloadUrl"] = "https://my.microsoftpersonalcontent.com/download/" + idOf(path)
		}
		return o
	}
	routes := http.NewServeMux()
	routes.HandleFunc("POST /v1.0/token", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, object{"token": "playground"}) })
	routes.HandleFunc("GET "+api+"/shares/{share}/driveitem", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("share") != "u!"+base64.RawURLEncoding.EncodeToString([]byte(oneDriveLink)) {
			http.NotFound(w, r)
			return
		}
		f, err := os.Stat(cloudDir)
		must(err)
		reply(w, 200, item("", f))
	})
	routes.HandleFunc("GET "+api+"/drives/"+drive+"/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		path, ok := pathOf(r.PathValue("id"))
		f, err := os.Stat(filepath.Join(cloudDir, path))
		if !ok || err != nil {
			http.NotFound(w, r)
			return
		}
		reply(w, 200, item(path, f))
	})
	routes.HandleFunc("GET "+api+"/drives/"+drive+"/items/{id}/children", func(w http.ResponseWriter, r *http.Request) {
		items := []object{}
		path, ok := pathOf(r.PathValue("id"))
		if !ok || children(path, func(path string, f fs.FileInfo) { items = append(items, item(path, f)) }) != nil {
			http.NotFound(w, r)
			return
		}
		reply(w, 200, object{"value": items})
	})
	routes.HandleFunc("GET /download/{id}", func(w http.ResponseWriter, r *http.Request) {
		if path, ok := pathOf(r.PathValue("id")); ok {
			serveFile(w, r, path)
		}
	})
	return routes
}

// ---------------------------------------------------------------- Google Drive

var parentFolder = regexp.MustCompile(`^'([\w-]+)' in parents`)

func (c *cloud) google() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		m := parentFolder.FindStringSubmatch(r.URL.Query().Get("q"))
		if m == nil {
			http.NotFound(w, r)
			return
		}
		id := m[1]
		if id == "playground-mods" {
			id = idOf("")
		}
		path, ok := pathOf(id)
		files := []object{}
		err := children(path, func(path string, f fs.FileInfo) {
			o := object{"id": idOf(path), "name": f.Name(), "mimeType": "application/zip", "modifiedTime": f.ModTime().UTC().Format(time.RFC3339Nano)}
			if f.IsDir() {
				o["mimeType"] = "application/vnd.google-apps.folder"
			} else {
				o["size"] = fmt.Sprint(f.Size())
			}
			files = append(files, o)
		})
		if !ok || err != nil {
			http.NotFound(w, r)
			return
		}
		reply(w, 200, object{"files": files})
	})
	routes.HandleFunc("GET /drive/v3/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		if path, ok := pathOf(r.PathValue("id")); ok {
			serveFile(w, r, path)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != password {
			http.Error(w, "unknown key", http.StatusForbidden)
			return
		}
		routes.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- Dropbox

func (c *cloud) dropbox() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("POST /2/files/list_folder", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Path string
			Link struct{ URL string } `json:"shared_link"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		path := strings.TrimPrefix(in.Path, "/")
		entries := []object{}
		err := children(path, func(path string, f fs.FileInfo) {
			tag := "file"
			if f.IsDir() {
				tag = "folder"
			}
			entries = append(entries, object{".tag": tag, "id": idOf(path), "name": f.Name(), "size": f.Size(), "rev": fmt.Sprint(f.ModTime().UnixNano())})
		})
		if in.Link.URL != dropboxLink || err != nil {
			reply(w, http.StatusConflict, object{"error": "not_found"})
			return
		}
		reply(w, 200, object{"entries": entries})
	})
	routes.HandleFunc("POST /2/sharing/get_shared_link_file", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Path string }
		json.Unmarshal([]byte(r.Header.Get("Dropbox-API-Arg")), &in)
		if path := strings.TrimPrefix(in.Path, "/"); filepath.IsLocal(path) {
			serveFile(w, r, path)
		}
	})
	return withPassword(password, routes)
}

func withPassword(user string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, pass, _ := r.BasicAuth()
		if name != user || pass != password {
			w.Header().Set("WWW-Authenticate", "Basic")
			http.Error(w, "wrong name or password", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- WebDAV and Nextcloud

func davAt(prefix string) http.Handler {
	dav := &webdav.Handler{Prefix: prefix, FileSystem: webdav.Dir(cloudDir), LockSystem: webdav.NewMemLS()}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
			dav.ServeHTTP(w, r)
		default:
			http.Error(w, "read only", http.StatusForbidden)
		}
	})
}

func (c *cloud) webDAV() http.Handler { return withPassword(password, davAt("/mods")) }

func (c *cloud) nextcloud() http.Handler {
	routes := http.NewServeMux()
	for _, prefix := range []string{"/public.php/dav/files/playground", "/public.php/webdav"} {
		routes.Handle(prefix+"/", withPassword(nextcloudUser(prefix), davAt(prefix)))
	}
	return routes
}

// nextcloudUser: newer versions call everybody anonymous, older ones use the token of the link as name.
func nextcloudUser(prefix string) string {
	if strings.HasSuffix(prefix, "webdav") {
		return "playground"
	}
	return "anonymous"
}

// startNetworkDrive shares the folder the way Windows does.
func startNetworkDrive() {
	settings := `[global]
   server role = standalone server
   map to guest = never
   bind interfaces only = yes
   interfaces = lo
   smb ports = 445
   disable netbios = yes
   load printers = no
   log file = /dev/null
   pid directory = /run
[mods]
   path = ` + cloudDir + `
   read only = yes
   force user = root
`
	must(os.WriteFile("/etc/samba/smb.conf", []byte(settings), 0o644))
	addNetworkUser()
	keepRunning("smbd", "--foreground", "--no-process-group")
}
