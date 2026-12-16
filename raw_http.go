package apptest

import (
	"bytes"
	"crypto/tls"
	"io"
	"net/http"
)

// RawResponse is the direct HTTP response from the test server (without going through the UI).
type RawResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

var rawHTTPClient = &http.Client{
	Timeout: stepTimeout,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// DoRawRequest executes an HTTP request against a.base (loopback HTTPS with test TLS).
// cookies may be nil; headers may be nil.
func (a *RunningApp) DoRawRequest(method, path string, body []byte, headers map[string]string, cookies []*http.Cookie) RawResponse {
	a.t.Helper()
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, a.base+path, bodyReader)
	if err != nil {
		a.t.Fatalf("apptest: raw request %s %s: %v", method, path, err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := rawHTTPClient.Do(req)
	if err != nil {
		a.t.Fatalf("apptest: raw request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatalf("apptest: read raw response %s %s: %v", method, path, err)
	}
	return RawResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Body:       respBody,
	}
}
