// Package update checks the public MochiClip release feed. Only a validated
// version label crosses the boundary to the UI, never a server-supplied URL.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	latestURL   = "https://api.github.com/repos/skysliences/MacCopy/releases/latest"
	releaseBase = "https://github.com/skysliences/MacCopy/releases/tag/"
	maxResponse = 1 << 20
)

// Windows stores each version component in an unsigned 16-bit field.
func parseVersion(raw string) ([3]uint16, bool) {
	var v [3]uint16
	parts := strings.SplitN(raw, ".", 4)
	if len(parts) != len(v) {
		return v, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return v, false
		}
		v[i] = uint16(n)
	}
	return v, true
}

func parseTag(tag string) ([3]uint16, bool) {
	raw, ok := strings.CutPrefix(tag, "v")
	if !ok {
		return [3]uint16{}, false
	}
	return parseVersion(raw)
}

// ReleaseURL validates the tag again before opening a link from the UI.
func ReleaseURL(tag string) (string, error) {
	if _, ok := parseTag(tag); !ok {
		return "", errors.New("发布版本号无效")
	}
	return releaseBase + tag, nil
}

// Check compares the installed X.Y.Z locally. Returns a newer stable vX.Y.Z
// tag, or an empty string if the current version is already at least as new.
func Check(ctx context.Context, current string) (string, error) {
	return check(ctx, current, http.DefaultTransport)
}

func check(ctx context.Context, current string, transport http.RoundTripper) (string, error) {
	installed, ok := parseVersion(current)
	if !ok {
		return "", errors.New("本地版本号无效")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// No cookies, credentials, version, device information or request body.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MochiClip")
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("无法连接 GitHub，请检查网络后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("GitHub 检查更新失败（HTTP %d）", resp.StatusCode)
	}

	// Bound the decoded response even when transfer lengths are absent or
	// compressed. Reading one extra byte distinguishes exact size from overflow.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return "", errors.New("读取 GitHub 发布信息失败")
	}
	if len(data) > maxResponse {
		return "", errors.New("GitHub 发布信息过大")
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(data, &release); err != nil || release.Draft || release.Prerelease {
		return "", errors.New("未能获取有效的正式版发布信息")
	}
	available, ok := parseTag(release.Tag)
	if !ok {
		return "", errors.New("GitHub 发布版本号无效")
	}
	if slices.Compare(available[:], installed[:]) <= 0 {
		return "", nil
	}
	return release.Tag, nil
}
