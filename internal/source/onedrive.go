package source

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var oneDriveKind = kind{form.Kind{
	ID: "onedrive", Name: "OneDrive", Icon: "cloud",
	Summary: "Through a share link, without signing in",
	Help: []string{
		"Open the folder with the mods on onedrive.live.com.",
		"Click Share and choose that everybody with the link can view.",
		"Copy the link and paste it here.",
		"BeamServ-UI sees only this folder. Treat the link like a password.",
	},
	Fields: []form.Field{{Key: "link", Label: "Share link", Type: form.Password, Icon: "link", Placeholder: "https://1drv.ms/f/…"}},
}, newOneDrive}

// The website of OneDrive uses this public ID to open share links without an account.
const oneDriveApp = "5cbed6ac-a083-4e14-b191-b4ba07653de2"

var oneDriveLink = regexp.MustCompile(`^https://(1drv\.ms|onedrive\.live\.com|[a-z0-9-]+\.sharepoint\.com)/\S{5,800}$`)

type oneDrive struct {
	tokenURL, api string
	share         string
	drive         string // known after the first look at the folder
	client        *http.Client
	token         string
	tokenUntil    time.Time
}

func newOneDrive(v form.Values) (Source, error) {
	if !oneDriveLink.MatchString(v["link"]) {
		return nil, Error("This is not a OneDrive share link")
	}
	return &oneDrive{
		tokenURL: "https://api-badgerp.svc.ms/v1.0/token",
		api:      "https://my.microsoftpersonalcontent.com/_api/v2.0",
		share:    "u!" + base64.RawURLEncoding.EncodeToString([]byte(v["link"])),
		client:   newClient(),
	}, nil
}

func (o *oneDrive) authorize(ctx context.Context) error {
	if time.Now().Before(o.tokenUntil) {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"appId": oneDriveApp})
	req, err := http.NewRequestWithContext(ctx, "POST", o.tokenURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := o.client.Do(req)
	if err != nil {
		return errUnreachable
	}
	var reply struct {
		Token string `json:"token"`
	}
	if err := readJSON(res, &reply); err != nil || res.StatusCode != http.StatusOK || reply.Token == "" {
		return Error("OneDrive grants no access")
	}
	o.token, o.tokenUntil = reply.Token, time.Now().Add(6*time.Hour)
	return nil
}

func (o *oneDrive) get(ctx context.Context, address string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	if err := o.authorize(ctx); err != nil {
		return err
	}
	req, err := get(ctx, address)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Badger "+o.token)
	req.Header.Set("Prefer", "autoredeem")
	res, err := o.client.Do(req)
	if err != nil {
		return errUnreachable
	}
	switch res.StatusCode {
	case http.StatusOK:
		return readJSON(res, into)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		o.tokenUntil = time.Time{}
		res.Body.Close()
		return Error("The link is invalid or not shared with everybody")
	}
	res.Body.Close()
	return statusError(res.StatusCode)
}

type driveItem struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified string    `json:"lastModifiedDateTime"`
	CTag     string    `json:"cTag"`
	ETag     string    `json:"eTag"`
	Folder   *struct{} `json:"folder"`
	File     *struct{} `json:"file"`
	Parent   struct {
		Drive string `json:"driveId"`
	} `json:"parentReference"`
	URL      string `json:"@content.downloadUrl"`
	GraphURL string `json:"@microsoft.graph.downloadUrl"`
}

func (i driveItem) stamp() string {
	tag := i.CTag
	if tag == "" {
		tag = i.ETag
	}
	return fmt.Sprintf("%d|%s|%s", i.Size, i.Modified, tag)
}

func (o *oneDrive) root(ctx context.Context) (item driveItem, err error) {
	if err := o.get(ctx, o.api+"/shares/"+o.share+"/driveitem", &item); err != nil {
		return item, err
	}
	if item.Folder == nil {
		return item, Error("The link leads to a file, not to a folder")
	}
	o.drive = item.Parent.Drive
	return item, nil
}

func (o *oneDrive) itemURL(id string) string {
	return o.api + "/drives/" + url.PathEscape(o.drive) + "/items/" + url.PathEscape(id)
}

func (o *oneDrive) Files(ctx context.Context) ([]File, error) {
	root, err := o.root(ctx)
	if err != nil {
		return nil, err
	}
	return walk(root.ID, func(id string) (entries []entry, err error) {
		for next := o.itemURL(id) + "/children?%24top=200"; next != ""; {
			var page struct {
				Value []driveItem `json:"value"`
				Next  string      `json:"@odata.nextLink"`
			}
			if err := o.get(ctx, next, &page); err != nil {
				return nil, err
			}
			for _, item := range page.Value {
				switch {
				case item.Folder != nil:
					entries = append(entries, entry{folder: item.ID, File: File{Name: item.Name}})
				case item.File != nil:
					entries = append(entries, entry{File: File{ID: item.ID, Name: item.Name, Size: item.Size, Stamp: item.stamp()}})
				}
			}
			next = page.Next
		}
		return entries, nil
	})
}

func (o *oneDrive) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	if o.drive == "" {
		if _, err := o.root(ctx); err != nil {
			return nil, err
		}
	}
	var item driveItem
	if err := o.get(ctx, o.itemURL(f.ID), &item); err != nil {
		return nil, err
	}
	address := item.URL
	if address == "" {
		address = item.GraphURL
	}
	if address == "" {
		return nil, Error("OneDrive offers no download")
	}
	req, err := get(ctx, address)
	if err != nil {
		return nil, err
	}
	return resume(o.client, req, offset)
}
