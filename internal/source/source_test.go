package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

func init() { retryPause = time.Millisecond }

// content is what every source in these tests offers.
var content = map[string]string{
	"one.zip":             strings.Repeat("1", 50_000),
	"sub/two.zip":         strings.Repeat("22", 40_000),
	"sub/deep/Drüben.zip": "three",
}

func folderWithContent(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range content {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// checkSource lists everything and downloads it.
func checkSource(t *testing.T, s Source) {
	t.Helper()
	files, err := s.Files(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(content) {
		t.Fatalf("got %d files: %v", len(files), files)
	}
	for _, f := range files {
		if f.Size != int64(len(content[f.Path])) || f.Name != path.Base(f.Path) || f.ID == "" || f.Stamp == "" {
			t.Errorf("wrong details: %+v", f)
		}
		target := filepath.Join(t.TempDir(), "file")
		if err := Download(t.Context(), s, f, target, func(float64) {}); err != nil {
			t.Fatal(f.Path, err)
		}
		if raw, _ := os.ReadFile(target); string(raw) != content[f.Path] {
			t.Errorf("%s: wrong content", f.Path)
		}
		rest, err := s.Open(t.Context(), f, 3)
		if err != nil {
			t.Fatal(f.Path, err)
		}
		if raw, _ := io.ReadAll(rest); string(raw) != content[f.Path][3:] {
			t.Errorf("%s: does not continue at the offset", f.Path)
		}
		rest.Close()
	}
}

func connect(t *testing.T, kind string, v form.Values) Source {
	t.Helper()
	s, err := Connect(kind, v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEveryKindIsComplete(t *testing.T) {
	for _, k := range Kinds() {
		if k.ID == "" || k.Name == "" || k.Icon == "" || k.Summary == "" || len(k.Help) == 0 || len(k.Fields) == 0 {
			t.Errorf("%s lacks something", k.ID)
		}
		if _, err := Connect(k.ID, form.Values{}); k.ID != "smb" && err == nil {
			t.Errorf("%s accepts empty settings", k.ID)
		}
	}
}

func TestFolder(t *testing.T) {
	dir := folderWithContent(t)
	if os.Symlink("/etc", filepath.Join(dir, "link")) != nil {
		t.Log("no links on this system")
	}
	checkSource(t, connect(t, "folder", form.Values{"path": dir}))
	if _, err := connect(t, "folder", form.Values{"path": filepath.Join(dir, "missing")}).Files(t.Context()); !errors.Is(err, errNotFound) {
		t.Error(err)
	}
}

// davServer asks for a login and serves the content below a prefix.
func davServer(t *testing.T, prefix, user, password string) *httptest.Server {
	handler := &webdav.Handler{Prefix: prefix, FileSystem: webdav.Dir(folderWithContent(t)), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != user || p != password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.URL.Path, prefix) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestWebDAV(t *testing.T) {
	server := davServer(t, "/dav/My mods", "anna", "secret")
	address := server.URL + "/dav/My%20mods"
	checkSource(t, connect(t, "webdav", form.Values{"url": address, "user": "anna", "password": "secret"}))
	if _, err := connect(t, "webdav", form.Values{"url": address, "user": "anna", "password": "x"}).Files(t.Context()); !errors.Is(err, errLogin) {
		t.Error(err)
	}
}

func TestNextcloud(t *testing.T) {
	current := davServer(t, "/cloud/public.php/dav/files/Token123", "anonymous", "secret")
	checkSource(t, connect(t, "nextcloud", form.Values{"link": current.URL + "/cloud/index.php/s/Token123", "password": "secret"}))
	open := davServer(t, "/public.php/dav/files/Token123", "", "")
	checkSource(t, connect(t, "nextcloud", form.Values{"link": open.URL + "/s/Token123?path=/"}))
	older := davServer(t, "/public.php/webdav", "Token123", "")
	checkSource(t, connect(t, "nextcloud", form.Values{"link": older.URL + "/s/Token123"}))
	if _, err := connect(t, "nextcloud", form.Values{"link": older.URL + "/s/Other"}).Files(t.Context()); err == nil {
		t.Error("a wrong link must not work")
	}
}

// children lists what is directly in a folder of content. Folders are marked with a slash at the end.
func children(folder string) (names []string) {
	for name := range content {
		rest, ok := strings.CutPrefix(name, folder)
		if !ok {
			continue
		}
		if i := strings.Index(rest, "/"); i >= 0 {
			rest = rest[:i+1]
		}
		if !slices.Contains(names, rest) {
			names = append(names, rest)
		}
	}
	slices.Sort(names)
	return names
}

func reply(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }

func serve(t *testing.T, handler http.HandlerFunc) string {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func TestGoogleDrive(t *testing.T) {
	const root = "root-folder-id"
	address := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "key" || strings.Contains(r.URL.String(), "key=key") {
			t.Error("the key belongs into the header")
		}
		if id := strings.TrimPrefix(r.URL.Path, "/"); id != "" {
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content[strings.ReplaceAll(id, "|", "/")]))
			return
		}
		folder := strings.Split(r.URL.Query().Get("q"), "'")[1]
		folder = strings.TrimPrefix(strings.TrimPrefix(folder, root), "|")
		names := children(strings.ReplaceAll(folder, "|", "/"))
		page := map[string]any{}
		if len(names) > 1 && r.URL.Query().Get("pageToken") == "" {
			page["nextPageToken"], names = "more", names[:1]
		} else if len(names) > 1 {
			names = names[1:]
		}
		var files []map[string]string
		for _, n := range names {
			full := folder + strings.ReplaceAll(n, "/", "|")
			f := map[string]string{"id": full, "name": strings.TrimSuffix(n, "/"), "mimeType": "application/vnd.google-apps.folder"}
			if !strings.HasSuffix(n, "/") {
				f["mimeType"], f["size"], f["modifiedTime"] = "application/zip", fmt.Sprint(len(content[strings.ReplaceAll(full, "|", "/")])), "now"
			}
			files = append(files, f)
		}
		page["files"] = files
		reply(w, page)
	})
	s := connect(t, "googledrive", form.Values{"link": "https://drive.google.com/drive/folders/" + root + "?usp=sharing", "key": "key"}).(*googleDrive)
	s.api = address
	checkSource(t, s)
}

func TestDropbox(t *testing.T) {
	const link = "https://www.dropbox.com/scl/fo/abc"
	var left []string // of a list that comes in two parts
	address := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "key" || p != "secret" {
			t.Error("not signed in")
		}
		var args struct {
			Path, URL string
			Link      struct{ URL string } `json:"shared_link"`
		}
		if r.URL.Path == "/sharing/get_shared_link_file" {
			json.Unmarshal([]byte(r.Header.Get("Dropbox-API-Arg")), &args)
			if args.URL != link {
				t.Error("wrong link")
			}
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content[strings.TrimPrefix(args.Path, "/")]))
			return
		}
		names, folder := left, ""
		left = nil
		if r.URL.Path == "/files/list_folder" {
			json.NewDecoder(r.Body).Decode(&args)
			if args.Link.URL != link {
				t.Error("wrong link")
			}
			if args.Path != "" {
				folder = strings.TrimPrefix(args.Path, "/") + "/"
			}
			names = children(folder)
			if len(names) > 1 {
				names, left = names[:1], names[1:]
			}
			for i := range left {
				left[i] = folder + left[i]
			}
			for i := range names {
				names[i] = folder + names[i]
			}
		}
		entries := []map[string]any{}
		for _, n := range names {
			e := map[string]any{".tag": "folder", "name": path.Base(n)}
			if !strings.HasSuffix(n, "/") {
				e[".tag"], e["id"], e["size"], e["rev"] = "file", "id:"+n, len(content[n]), "1"
			}
			entries = append(entries, e)
		}
		reply(w, map[string]any{"entries": entries, "cursor": "c", "has_more": left != nil})
	})
	s := connect(t, "dropbox", form.Values{"link": link, "key": "key", "secret": "secret"}).(*dropbox)
	s.api, s.content = address, address
	checkSource(t, s)
	if got := asciiJSON([]byte(`"ü🚗"`)); got != `"\u00fc\ud83d\ude97"` {
		t.Error("wrong escapes:", got)
	}
}

func TestOneDrive(t *testing.T) {
	status := http.StatusOK
	var address string
	address = serve(t, func(w http.ResponseWriter, r *http.Request) {
		name := func(id string) string { return strings.ReplaceAll(strings.TrimPrefix(id, "root"), "|", "/") }
		p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		item := func(id string) map[string]any {
			full := name(id)
			i := map[string]any{"id": id, "name": path.Base(full)}
			if strings.HasSuffix(full, "/") {
				i["folder"] = struct{}{}
				return i
			}
			i["file"], i["size"], i["cTag"], i["@content.downloadUrl"] = struct{}{}, len(content[full]), "tag", address+"/download/"+id
			return i
		}
		switch {
		case p[0] == "token":
			reply(w, map[string]string{"token": "T"})
		case p[0] == "download":
			if r.Header.Get("Authorization") != "" {
				t.Error("the token must not be sent to another address")
			}
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content[name(p[1])]))
		case status != http.StatusOK:
			w.WriteHeader(status)
		case p[0] == "shares":
			reply(w, map[string]any{"id": "root", "folder": struct{}{}, "parentReference": map[string]string{"driveId": "D"}})
		case p[len(p)-1] == "children":
			folder, items := name(p[3]), []any{}
			for _, n := range children(folder) {
				items = append(items, item(strings.ReplaceAll(folder+n, "/", "|")))
			}
			if len(items) > 1 && r.URL.Query().Get("page") == "" {
				reply(w, map[string]any{"value": items[:1], "@odata.nextLink": address + r.URL.EscapedPath() + "?page=2"})
			} else if len(items) > 1 {
				reply(w, map[string]any{"value": items[1:]})
			} else {
				reply(w, map[string]any{"value": items})
			}
		default:
			reply(w, item(p[3]))
		}
	})
	open := func() *oneDrive {
		s := connect(t, "onedrive", form.Values{"link": "https://1drv.ms/f/secret123"}).(*oneDrive)
		s.tokenURL, s.api = address+"/token", address
		return s
	}
	checkSource(t, open())
	status = http.StatusForbidden
	if _, err := open().Files(t.Context()); err == nil || strings.Contains(err.Error(), "secret") {
		t.Error("expected a message without the link, got", err)
	}
}

// shaky breaks off after some bytes.
type shaky struct {
	data   string
	breaks int
}

func (s *shaky) Files(context.Context) ([]File, error) { return nil, nil }

func (s *shaky) Open(_ context.Context, _ File, offset int64) (io.ReadCloser, error) {
	if s.breaks--; s.breaks < 0 {
		return io.NopCloser(strings.NewReader(s.data[offset:])), nil
	}
	if s.breaks%2 == 0 {
		return nil, errors.New("no connection")
	}
	return io.NopCloser(io.MultiReader(strings.NewReader(s.data[offset:offset+100]), broken{})), nil
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestDownloadContinues(t *testing.T) {
	data := strings.Repeat("0123456789", 500)
	target := filepath.Join(t.TempDir(), "file")
	if err := Download(t.Context(), &shaky{data, 5}, File{Size: int64(len(data))}, target, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(target); string(raw) != data {
		t.Error("wrong content")
	}
	if err := Download(t.Context(), &shaky{data, 0}, File{Size: 10}, target, func(float64) {}); err == nil {
		t.Error("a file that grew must be refused")
	}
}
