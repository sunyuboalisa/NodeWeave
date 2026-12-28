package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifiedUpdate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	old := http.DefaultClient
	defer func() { http.DefaultClient = old }()
	app := &App{ctx: context.Background()}
	const v = "99.1.0"
	file := assetName(v)
	if file == "" {
		t.Skip("unsupported architecture")
	}
	data := "package contents"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	http.DefaultClient = &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
		var content string
		switch req.URL.String() {
		case releaseAPI:
			content = fmt.Sprintf(`{"tag_name":"v%s","assets":[{"name":"%s","digest":"%s"}]}`, v, file, digest)
		case releaseRoot + "v" + v + "/" + file:
			content = data
		default:
			return nil, fmt.Errorf("unexpected URL")
		}
		return &http.Response{Request: req, StatusCode: 200, Body: io.NopCloser(strings.NewReader(content))}, nil
	})}
	if _, e := app.DownloadUpdate("99.0.0"); e == nil {
		t.Fatal("accepted stale version")
	}
	data += "!"
	if _, e := app.DownloadUpdate(v); e == nil {
		t.Fatal("accepted corrupt content")
	}
	dir := filepath.Join(home, "Downloads")
	if list, e := os.ReadDir(dir); e != nil || len(list) != 0 {
		t.Fatal("partial download retained", e)
	}
	data = strings.TrimSuffix(data, "!")
	dest, e := app.DownloadUpdate(v)
	if e != nil || dest != filepath.Join(dir, file) {
		t.Fatal(dest, e)
	}
	if _, e = app.DownloadUpdate(v); e == nil {
		t.Fatal("overwrote existing file")
	}
}
