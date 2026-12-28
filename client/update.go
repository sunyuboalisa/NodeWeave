package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed VERSION
var versionText string

func (a *App) Version() string { return strings.TrimSpace(versionText) }

const releaseAPI = "https://api.github.com/repos/sunyuboalisa/NodeWeave/releases/latest"
const releaseRoot = "https://github.com/sunyuboalisa/NodeWeave/releases/download/"

type ReleaseInfo struct {
	Version, File string
	digest        string
}

var stable = regexp.MustCompile("^(0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})$")

func newer(v, current string) bool {
	if !stable.MatchString(v) || !stable.MatchString(current) {
		return false
	}
	old := strings.Split(current, ".")
	for i, s := range strings.Split(v, ".") {
		x, _ := strconv.Atoi(s)
		y, _ := strconv.Atoi(old[i])
		if x != y {
			return x > y
		}
	}
	return false
}
func assetName(v string) string {
	suffix := map[string]string{"windows": "windows-amd64.zip", "linux": "linux-amd64.deb", "darwin": "macos-universal.zip"}[runtime.GOOS]
	if suffix == "" || runtime.GOOS != "darwin" && runtime.GOARCH != "amd64" {
		return ""
	}
	return "NodeWeave-" + v + "-" + suffix
}
func fetch(ctx context.Context, url string) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 || resp.Request.URL.Scheme != "https" {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
func (a *App) CheckUpdate() (ReleaseInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	body, e := fetch(ctx, releaseAPI)
	if e != nil {
		return ReleaseInfo{}, e
	}
	defer body.Close()
	var r struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct{ Name, Digest string }
	}
	if e = json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&r); e != nil {
		return ReleaseInfo{}, e
	}
	v, ok := strings.CutPrefix(r.Tag, "v")
	if !ok || !stable.MatchString(v) || r.Draft || r.Prerelease {
		return ReleaseInfo{}, fmt.Errorf("发布版本无效")
	}
	if !newer(v, a.Version()) {
		return ReleaseInfo{}, nil
	}
	name := assetName(v)
	for _, f := range r.Assets {
		if name != "" && f.Name == name && regexp.MustCompile("^sha256:[0-9a-f]{64}$").MatchString(f.Digest) {
			return ReleaseInfo{v, name, f.Digest}, nil
		}
	}
	return ReleaseInfo{}, fmt.Errorf("尚无可校验的本平台安装包")
}
func (a *App) DownloadUpdate(version string) (string, error) {
	u, e := a.CheckUpdate()
	if e != nil {
		return "", e
	}
	if u.File == "" || version != u.Version {
		return "", fmt.Errorf("版本已变化，请重新检查")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	body, e := fetch(ctx, releaseRoot+"v"+version+"/"+u.File)
	if e != nil {
		return "", e
	}
	defer body.Close()
	home, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	dir := filepath.Join(home, "Downloads")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	tmp, e := os.CreateTemp(dir, ".nodeweave-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	_, e = io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(body, 512<<20))
	ce := tmp.Close()
	if e != nil {
		return "", e
	}
	if ce != nil {
		return "", ce
	}
	if fmt.Sprintf("sha256:%x", hash.Sum(nil)) != u.digest {
		return "", fmt.Errorf("安装包校验失败")
	}
	dest := filepath.Join(dir, u.File)
	if e = os.Link(tmp.Name(), dest); e != nil {
		return "", e
	}
	return dest, nil
}
