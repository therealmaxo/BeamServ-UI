package source

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var dropboxKind = kind{form.Kind{
	ID: "dropbox", Name: "Dropbox", Icon: "cloud",
	Summary: "Through a share link and a free app of your own",
	Help: []string{
		"Open the folder on dropbox.com, click Share and copy the link.",
		"Open dropbox.com/developers/apps and create an app with scoped access to an app folder. The name does not matter.",
		"Tick files.metadata.read and sharing.read under Permissions and submit.",
		"Copy the app key and the app secret from Settings.",
	},
	HelpURL: "https://www.dropbox.com/developers/apps",
	Fields: []form.Field{
		{Key: "link", Label: "Share link", Type: form.Password, Icon: "link", Placeholder: "https://www.dropbox.com/scl/fo/…"},
		{Key: "key", Label: "App key", Type: form.Text, Icon: "key"},
		{Key: "secret", Label: "App secret", Type: form.Password, Icon: "lock"},
	},
}, newDropbox}

type dropbox struct {
	api, content string
	link         string
	key, secret  string
	client       *http.Client
}

func newDropbox(v form.Values) (Source, error) {
	if !strings.HasPrefix(v["link"], "https://www.dropbox.com/") && !strings.HasPrefix(v["link"], "https://dropbox.com/") {
		return nil, Error("This is not a Dropbox share link")
	}
	return &dropbox{"https://api.dropboxapi.com/2", "https://content.dropboxapi.com/2", v["link"], v["key"], v["secret"], newClient()}, nil
}

type dropboxPage struct {
	Entries []struct {
		Tag      string `json:".tag"`
		ID       string `json:"id"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		Revision string `json:"rev"`
	} `json:"entries"`
	Cursor string `json:"cursor"`
	More   bool   `json:"has_more"`
}

func (d *dropbox) call(ctx context.Context, path string, args any) (p dropboxPage, err error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	body, err := json.Marshal(args)
	if err != nil {
		return p, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.api+path, bytes.NewReader(body))
	if err != nil {
		return p, err
	}
	req.SetBasicAuth(d.key, d.secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.client.Do(req)
	if err != nil {
		return p, errUnreachable
	}
	switch res.StatusCode {
	case http.StatusOK:
		return p, readJSON(res, &p)
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		res.Body.Close()
		return p, Error("Dropbox rejects the app key, or the app lacks a permission")
	case http.StatusConflict: // how Dropbox reports that something does not exist
		res.Body.Close()
		return p, Error("The link is invalid or not shared with everybody")
	}
	res.Body.Close()
	return p, statusError(res.StatusCode)
}

func (d *dropbox) Files(ctx context.Context) ([]File, error) {
	// Folders are paths here: "/" is the shared folder itself, "/a/" one below it.
	return walk("/", func(folder string) (entries []entry, err error) {
		page, err := d.call(ctx, "/files/list_folder", map[string]any{
			"path": strings.TrimSuffix(folder, "/"), "shared_link": map[string]string{"url": d.link},
		})
		for {
			if err != nil {
				return nil, err
			}
			for _, e := range page.Entries {
				switch e.Tag {
				case "folder":
					entries = append(entries, entry{folder: folder + e.Name + "/", File: File{Name: e.Name}})
				case "file":
					entries = append(entries, entry{File: File{ID: e.ID, Name: e.Name, Size: e.Size, Stamp: e.Revision}})
				}
			}
			if !page.More {
				return entries, nil
			}
			page, err = d.call(ctx, "/files/list_folder/continue", map[string]string{"cursor": page.Cursor})
		}
	})
}

func (d *dropbox) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	args, err := json.Marshal(map[string]string{"url": d.link, "path": "/" + f.Path})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.content+"/sharing/get_shared_link_file", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(d.key, d.secret)
	req.Header.Set("Dropbox-API-Arg", asciiJSON(args))
	return resume(d.client, req, offset)
}

// asciiJSON escapes everything that may not be in a header.
func asciiJSON(raw []byte) string {
	var out strings.Builder
	for _, r := range string(raw) {
		switch {
		case r < 0x7f:
			out.WriteRune(r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(&out, `\u%04x\u%04x`, 0xd800+r>>10, 0xdc00+r&0x3ff)
		default:
			fmt.Fprintf(&out, `\u%04x`, r)
		}
	}
	return out.String()
}
