package source

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var googleDriveKind = kind{form.Kind{
	ID: "googledrive", Name: "Google Drive", Icon: "cloud",
	Summary: "Through a share link and a free API key",
	Help: []string{
		"Share the folder in Google Drive with everybody who has the link, as viewer, and copy the link.",
		"Open console.cloud.google.com and create a project.",
		"Search for Google Drive API there and enable it.",
		"Create an API key under APIs & Services, Credentials. Restrict it to the Google Drive API.",
		"Paste the link and the key here.",
	},
	HelpURL: "https://console.cloud.google.com/apis/library/drive.googleapis.com",
	Fields: []form.Field{
		{Key: "link", Label: "Share link", Type: form.Password, Icon: "link", Placeholder: "https://drive.google.com/drive/folders/…"},
		{Key: "key", Label: "API key", Type: form.Password, Icon: "key"},
	},
}, newGoogleDrive}

var googleFolder = regexp.MustCompile(`^https://drive\.google\.com/\S*(?:folders/|[?&]id=)([\w-]{10,})`)

type googleDrive struct {
	api         string
	folder      string
	resourceKey string // older links need it
	key         string
	client      *http.Client
}

func newGoogleDrive(v form.Values) (Source, error) {
	m := googleFolder.FindStringSubmatch(v["link"])
	if m == nil {
		return nil, Error("This is not a link to a folder in Google Drive")
	}
	g := &googleDrive{api: "https://www.googleapis.com/drive/v3/files", folder: m[1], key: v["key"], client: newClient()}
	if link, err := url.Parse(v["link"]); err == nil {
		g.resourceKey = link.Query().Get("resourcekey")
	}
	return g, nil
}

func (g *googleDrive) request(ctx context.Context, path string, query url.Values) (*http.Request, error) {
	req, err := get(ctx, g.api+path+"?"+query.Encode())
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Goog-Api-Key", g.key)
	if g.resourceKey != "" {
		req.Header.Set("X-Goog-Drive-Resource-Keys", g.folder+"/"+g.resourceKey)
	}
	return req, nil
}

type googlePage struct {
	Files []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"mimeType"`
		Size     string `json:"size"` // empty for Google documents
		Modified string `json:"modifiedTime"`
		MD5      string `json:"md5Checksum"`
	} `json:"files"`
	Next string `json:"nextPageToken"`
}

func (g *googleDrive) page(ctx context.Context, folder, token string) (p googlePage, err error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	query := url.Values{
		"q":                         {"'" + folder + "' in parents and trashed=false"},
		"fields":                    {"nextPageToken,files(id,name,mimeType,size,modifiedTime,md5Checksum)"},
		"pageSize":                  {"1000"},
		"supportsAllDrives":         {"true"},
		"includeItemsFromAllDrives": {"true"},
	}
	if token != "" {
		query.Set("pageToken", token)
	}
	req, err := g.request(ctx, "", query)
	if err != nil {
		return p, err
	}
	res, err := g.client.Do(req)
	if err != nil {
		return p, errUnreachable
	}
	switch res.StatusCode {
	case http.StatusOK:
		return p, readJSON(res, &p)
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		res.Body.Close()
		return p, Error("Google rejects the API key, or the Drive API is not enabled")
	case http.StatusNotFound:
		res.Body.Close()
		return p, Error("The link is invalid or not shared with everybody")
	}
	res.Body.Close()
	return p, statusError(res.StatusCode)
}

func (g *googleDrive) Files(ctx context.Context) ([]File, error) {
	return walk(g.folder, func(folder string) (entries []entry, err error) {
		for token := ""; ; {
			page, err := g.page(ctx, folder, token)
			if err != nil {
				return nil, err
			}
			for _, f := range page.Files {
				size, err := strconv.ParseInt(f.Size, 10, 64)
				switch {
				case f.Type == "application/vnd.google-apps.folder":
					entries = append(entries, entry{folder: f.ID, File: File{Name: f.Name}})
				case err == nil:
					entries = append(entries, entry{File: File{ID: f.ID, Name: f.Name, Size: size, Stamp: f.Modified + "|" + f.MD5}})
				}
			}
			if token = page.Next; token == "" {
				return entries, nil
			}
		}
	})
}

func (g *googleDrive) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	req, err := g.request(ctx, "/"+url.PathEscape(f.ID), url.Values{"alt": {"media"}, "supportsAllDrives": {"true"}})
	if err != nil {
		return nil, err
	}
	return resume(g.client, req, offset)
}
