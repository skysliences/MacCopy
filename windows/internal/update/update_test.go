package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Tests use a request-level fake, with no socket or live GitHub access.
type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Header:        make(http.Header),
		ContentLength: -1,
		Body:          io.NopCloser(strings.NewReader(body)),
	}
}

func reply(body string) fakeTransport {
	return func(*http.Request) (*http.Response, error) {
		return response(http.StatusOK, body), nil
	}
}

func TestAnonymousCheckAndFixedLink(t *testing.T) {
	calls := 0
	transport := fakeTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		const endpoint = "https://api.github.com/repos/skysliences/MacCopy/releases/latest"
		if req.Method != http.MethodGet || req.URL.String() != endpoint || req.Body != nil {
			t.Fatal("unexpected request destination, method or payload")
		}
		wantHeaders := http.Header{
			"Accept":     {"application/vnd.github+json"},
			"User-Agent": {"MochiClip"},
		}
		if !reflect.DeepEqual(req.Header, wantHeaders) {
			t.Fatalf("unexpected headers: %v", req.Header)
		}
		if end, ok := req.Context().Deadline(); !ok || time.Until(end) > 15*time.Second || time.Until(end) <= 0 {
			t.Fatal("expected a timeout of at most 15s")
		}
		return response(200, `{"tag_name":"v2.10.0","draft":false,"prerelease":false,"html_url":"https://invalid.example/"}`), nil
	})
	tag, err := check(t.Context(), "2.9.99", transport)
	if err != nil || calls != 1 || tag != "v2.10.0" {
		t.Fatalf("got %q, error %v, %d calls", tag, err, calls)
	}
	link, err := ReleaseURL(tag)
	if err != nil || link != "https://github.com/skysliences/MacCopy/releases/tag/v2.10.0" {
		t.Fatalf("unexpected release link %q, %v", link, err)
	}
}

func TestVersionComparison(t *testing.T) {
	for _, tt := range []struct{ installed, tag, want string }{
		{"0.0.0", "v0.0.0", ""},
		{"1.0.1", "v1.0.1", ""},
		{"1.0.9", "v1.0.10", "v1.0.10"},
		{"1.10.0", "v1.9.65535", ""},
		{"10.0.0", "v9.65535.65535", ""},
		{"2.65535.65535", "v3.0.0", "v3.0.0"},
		{"65535.65535.65534", "v65535.65535.65535", "v65535.65535.65535"},
	} {
		tag, err := check(t.Context(), tt.installed, reply(`{"tag_name":"`+tt.tag+`"}`))
		if err != nil || tag != tt.want {
			t.Errorf("%s vs %s: got %q, %v", tt.installed, tt.tag, tag, err)
		}
	}
}

func TestRejectUntrustedVersions(t *testing.T) {
	bad := []string{"", "1", "1.2", "1.2.3.4", "v2.3.4", "2..4", "01.2.3", "2.03.4", "2.3.04",
		"65536.0.0", "2.65536.0", "2.3.65536", "-2.3.4", "2.+3.4", "2.３.4", "2.3.4-beta",
		"2.3.4+meta", " 2.3.4", "2.3.4\n", "2.3.4\x00", "2.3.4/../../evil", "2.3.4?url=evil", "2.3.4#frag"}
	tags := []string{"", "2.3.4", "V2.3.4", "https://evil.example/v2.3.4", "v2.3.4%2fevil"}
	for _, raw := range bad {
		tags = append(tags, "v"+raw)
		tag, err := check(t.Context(), raw, fakeTransport(func(*http.Request) (*http.Response, error) {
			t.Fatalf("network attempted for invalid local version %q", raw)
			return nil, nil
		}))
		if err == nil || tag != "" {
			t.Errorf("accepted local version %q", raw)
		}
	}
	for _, tag := range tags {
		if url, err := ReleaseURL(tag); err == nil || url != "" {
			t.Errorf("accepted link for %q", tag)
		}
		body, err := json.Marshal(map[string]string{"tag_name": tag})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := check(t.Context(), "0.0.0", reply(string(body))); err == nil || got != "" {
			t.Errorf("accepted remote version %q", tag)
		}
	}
}

func TestRejectStatusesAndRedirects(t *testing.T) {
	for _, status := range []int{100, 301, 302, 303, 307, 308, 403, 404, 429, 500} {
		calls := 0
		tag, err := check(t.Context(), "1.0.0", fakeTransport(func(*http.Request) (*http.Response, error) {
			calls++
			r := response(status, `{"tag_name":"v2.0.0"}`)
			r.Header.Set("Location", "https://evil.example/")
			return r, nil
		}))
		if err == nil || tag != "" || calls != 1 {
			t.Errorf("HTTP %d: returned %q, %v after %d calls", status, tag, err, calls)
		}
	}
}

func TestInvalidReleaseOrOversizedPayload(t *testing.T) {
	valid := `{"tag_name":"v2.0.0"}`
	boundary := valid + strings.Repeat(" ", (1<<20)-len(valid))
	if tag, err := check(t.Context(), "1.0.0", reply(boundary)); err != nil || tag != "v2.0.0" {
		t.Fatalf("exactly 1 MiB rejected: %v", err)
	}
	for i, bad := range []string{
		"", "{", "{}", "null", valid + valid, `{"tag_name":12}`,
		`{"tag_name":"v2.0.0","draft":true}`, `{"tag_name":"v2.0.0","prerelease":true}`,
		`{"tag_name":"v2.0.0","draft":"false"}`, boundary + " ",
	} {
		if tag, err := check(t.Context(), "1.0.0", reply(bad)); err == nil || tag != "" {
			t.Errorf("accepted invalid payload %d", i)
		}
	}
}

func TestNetworkReadErrorsAndCancellation(t *testing.T) {
	failure := fakeTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	if got, err := check(t.Context(), "1.0.0", failure); got != "" || err == nil {
		t.Fatal("network failure reported as success")
	}
	readErr := fakeTransport(func(*http.Request) (*http.Response, error) {
		r := response(200, "")
		reader, writer := io.Pipe()
		writer.CloseWithError(io.ErrUnexpectedEOF)
		r.Body = reader
		return r, nil
	})
	if got, err := check(t.Context(), "1.0.0", readErr); got != "" || err == nil {
		t.Fatal("response read failure reported as success")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, err := check(ctx, "1.0.0", fakeTransport(func(req *http.Request) (*http.Response, error) {
		cancel()
		return nil, req.Context().Err()
	}))
	if !errors.Is(err, context.Canceled) || got != "" {
		t.Fatalf("expected canceled request, got %q and %v", got, err)
	}
}
