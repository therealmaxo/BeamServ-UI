package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Parts by others are never shipped with BeamServ-UI. They are loaded from their official source and checked.
type download struct{ Name, URL, SHA256 string }

// Progress reports what is being done and how far it is, from 0 to 1.
type Progress func(what string, done float64)

var web = &http.Client{Timeout: 15 * time.Minute}

func (d download) load(ctx context.Context, progress Progress) ([]byte, error) {
	raw, err := fetch(ctx, d.URL, 200<<20, func(done float64) { progress(d.Name, done) })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", d.Name, err)
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != d.SHA256 {
		return nil, fmt.Errorf("%s: %w", d.Name, errors.New("The checksum is wrong"))
	}
	return raw, nil
}

func fetch(ctx context.Context, url string, limit int64, tick func(float64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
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
	var data bytes.Buffer
	chunk := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(chunk)
		data.Write(chunk[:n])
		switch {
		case int64(data.Len()) > limit:
			return nil, errors.New("The download is larger than expected")
		case err == io.EOF:
			return data.Bytes(), nil
		case err != nil:
			return nil, errors.New("The download broke off")
		}
		if res.ContentLength > 0 {
			tick(float64(data.Len()) / float64(res.ContentLength))
		}
	}
}
