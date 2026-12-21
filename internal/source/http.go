package source

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// newClient has no overall timeout, as downloads may take hours.
func newClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: time.Minute,
		Proxy:                 http.ProxyFromEnvironment,
	}}
}

const listTimeout = time.Minute

// readJSON reads the answer to a listing.
func readJSON(res *http.Response, into any) error {
	defer res.Body.Close()
	if json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(into) != nil {
		return errUnreadable
	}
	return nil
}

func statusError(code int) error { return Error(fmt.Sprintf("Answers with %d", code)) }

// resume asks for the rest of a file. Servers that ignore the request send the whole file, so the start is skipped.
func resume(client *http.Client, req *http.Request, offset int64) (io.ReadCloser, error) {
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	switch {
	case res.StatusCode == http.StatusPartialContent:
		return res.Body, nil
	case res.StatusCode == http.StatusOK:
		if _, err := io.CopyN(io.Discard, res.Body, offset); err != nil {
			res.Body.Close()
			return nil, err
		}
		return res.Body, nil
	}
	res.Body.Close()
	return nil, fmt.Errorf("status %d", res.StatusCode)
}

func get(ctx context.Context, address string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, errUnreadable
	}
	return req, nil
}
