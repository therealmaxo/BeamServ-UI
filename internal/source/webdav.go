package source

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var nextcloudKind = kind{form.Kind{
	ID: "nextcloud", Name: "Nextcloud", Icon: "cloud",
	Summary: "Through a share link, also for ownCloud",
	Help: []string{
		"Open the folder in Nextcloud, click the share symbol and create a share link.",
		"Viewing is enough as permission. A password for the link is a good idea.",
		"Copy the link and paste it here.",
	},
	Fields: []form.Field{
		{Key: "link", Label: "Share link", Type: form.Password, Icon: "link", Placeholder: "https://cloud.example.com/s/…"},
		{Key: "password", Label: "Password of the link", Type: form.Password, Icon: "lock", Optional: true},
	},
}, newNextcloud}

var webDAVKind = kind{form.Kind{
	ID: "webdav", Name: "WebDAV", Icon: "server",
	Summary: "For Synology, Hetzner, Koofr, pCloud and many others",
	Help: []string{
		"Look up the WebDAV address of your provider and append the folder with the mods.",
		"Create an app password if your provider offers it, instead of using your main password.",
		"An account that may only read is enough.",
	},
	Fields: []form.Field{
		{Key: "url", Label: "Address", Type: form.URL, Icon: "link", Placeholder: "https://dav.example.com/mods"},
		{Key: "user", Label: "Name", Type: form.Text, Icon: "user", Optional: true},
		{Key: "password", Label: "Password", Type: form.Password, Icon: "lock", Optional: true},
	},
}, func(v form.Values) (Source, error) { return newWebDAV(v["url"], v["user"], v["password"]) }}

type webDAV struct {
	base           *url.URL // ends with a slash
	user, password string
	client         *http.Client
}

func newWebDAV(address, user, password string) (*webDAV, error) {
	base, err := url.Parse(address)
	if err != nil || base.Host == "" {
		return nil, Error("The address is invalid")
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/"
	base.RawPath, base.RawQuery, base.Fragment, base.User = "", "", "", nil
	return &webDAV{base, user, password, newClient()}, nil
}

func (w *webDAV) request(ctx context.Context, method, path, body string) (*http.Request, error) {
	address := url.URL{Scheme: w.base.Scheme, Host: w.base.Host, Path: path}
	req, err := http.NewRequestWithContext(ctx, method, address.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	if w.user != "" || w.password != "" {
		req.SetBasicAuth(w.user, w.password)
	}
	req.Header.Set("X-Requested-With", "XMLHttpRequest") // older Nextcloud versions insist on it for share links
	return req, nil
}

const propfind = `<?xml version="1.0"?><propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/><getlastmodified/><getetag/></prop></propfind>`

type multistatus struct {
	Responses []struct {
		Href  string `xml:"DAV: href"`
		Stats []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				Collection *struct{} `xml:"DAV: resourcetype>collection"`
				Size       int64     `xml:"DAV: getcontentlength"`
				Modified   string    `xml:"DAV: getlastmodified"`
				ETag       string    `xml:"DAV: getetag"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

// list returns the content of a folder. Folders are paths on the server.
func (w *webDAV) list(ctx context.Context, folder string) ([]entry, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	req, err := w.request(ctx, "PROPFIND", folder, propfind)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")
	res, err := w.client.Do(req)
	if err != nil {
		return nil, errUnreachable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusMultiStatus:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errLogin
	case http.StatusNotFound:
		return nil, errNotFound
	case http.StatusOK, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return nil, Error("This address does not offer WebDAV")
	default:
		return nil, statusError(res.StatusCode)
	}
	var answer multistatus
	if xml.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&answer) != nil {
		return nil, errUnreadable
	}
	var entries []entry
	for _, r := range answer.Responses {
		href, err := url.Parse(r.Href)
		if err != nil {
			return nil, errUnreadable
		}
		// The answer also contains the folder itself. Only the path counts, so that nobody is sent elsewhere.
		here := strings.TrimSuffix(href.Path, "/")
		if path.Dir(here) != path.Clean(folder) {
			continue
		}
		for _, s := range r.Stats {
			switch {
			case !strings.Contains(s.Status, " 200 "):
			case s.Prop.Collection != nil:
				entries = append(entries, entry{folder: here + "/", File: File{Name: path.Base(here)}})
			default:
				entries = append(entries, entry{File: File{ID: strings.TrimPrefix(here, w.base.Path), Name: path.Base(here), Size: s.Prop.Size, Stamp: s.Prop.Modified + "|" + s.Prop.ETag}})
			}
		}
	}
	return entries, nil
}

func (w *webDAV) Files(ctx context.Context) ([]File, error) {
	return walk(w.base.Path, func(folder string) ([]entry, error) { return w.list(ctx, folder) })
}

func (w *webDAV) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	req, err := w.request(ctx, "GET", w.base.Path+f.ID, "")
	if err != nil {
		return nil, err
	}
	return resume(w.client, req, offset)
}

// ---------------------------------------------------------------- Nextcloud

var nextcloudLink = regexp.MustCompile(`^(https?://\S+?)(?:/index\.php)?/s/([A-Za-z0-9]+)(?:[/?#]\S*)?$`)

// nextcloud is a share link. Versions differ in where they offer it, so the first look finds out.
type nextcloud struct {
	ways []*webDAV
	way  *webDAV
}

func newNextcloud(v form.Values) (Source, error) {
	m := nextcloudLink.FindStringSubmatch(v["link"])
	if m == nil {
		return nil, Error("This is not a Nextcloud share link")
	}
	host, token, user := m[1], m[2], ""
	if v["password"] != "" {
		user = "anonymous"
	}
	current, err := newWebDAV(host+"/public.php/dav/files/"+token, user, v["password"])
	if err != nil {
		return nil, err
	}
	older, err := newWebDAV(host+"/public.php/webdav", token, v["password"])
	if err != nil {
		return nil, err
	}
	return &nextcloud{ways: []*webDAV{current, older}}, nil
}

func (n *nextcloud) Files(ctx context.Context) (files []File, err error) {
	if n.way != nil {
		return n.way.Files(ctx)
	}
	for _, way := range n.ways {
		files, err = way.Files(ctx)
		if err == nil {
			n.way = way
			return files, nil
		}
		if errors.Is(err, errUnreachable) {
			return nil, err
		}
	}
	if errors.Is(err, errNotFound) || errors.Is(err, errLogin) {
		return nil, Error("The link is invalid or needs a password")
	}
	return nil, err
}

func (n *nextcloud) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	if n.way == nil {
		if _, err := n.Files(ctx); err != nil {
			return nil, err
		}
	}
	return n.way.Open(ctx, f, offset)
}
