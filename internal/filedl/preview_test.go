package filedl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gammons/slk/internal/slackhttp"
)

func TestPreviewPathStaysInsideRoot(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		fileID, name string
	}{
		{"F123", "notes.md"},
		{"F123", "../../etc/passwd"},
		{"F123", "..\\..\\evil.txt"},
		{"F123", ".."},
		{"F123", "/abs/path.txt"},
		{"../../x", "a.txt"},
		{"F1/../../x", "a.txt"},
		{"", "a.txt"},
		{"F1", "\x00\x01bad\nname.txt"},
	}
	for _, c := range cases {
		p, err := PreviewPath(root, c.fileID, "https://files.slack.com/files-pri/T-F/a", c.name)
		if err != nil {
			t.Fatalf("PreviewPath(%q, %q): %v", c.fileID, c.name, err)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			t.Errorf("PreviewPath(%q, %q) = %q, outside %q", c.fileID, c.name, p, root)
		}
		// Exactly <key>/<name>: one directory below root.
		if parts := strings.Split(rel, string(filepath.Separator)); len(parts) != 2 {
			t.Errorf("PreviewPath(%q, %q) rel = %q, want <key>/<name>", c.fileID, c.name, rel)
		}
	}
}

func TestPreviewPathKeys(t *testing.T) {
	root := filepath.Join("cache", "slk", "previews")
	got, err := PreviewPath(root, "F0ABC", "u", "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "F0ABC", "notes.md"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// An unusable ID falls back to a URL hash: stable, and distinct per URL.
	a1, _ := PreviewPath(root, "", "https://x/a", "n.txt")
	a2, _ := PreviewPath(root, "../x", "https://x/a", "n.txt")
	b, _ := PreviewPath(root, "", "https://x/b", "n.txt")
	if a1 != a2 {
		t.Errorf("hash key unstable: %q vs %q", a1, a2)
	}
	if a1 == b {
		t.Errorf("different URLs share a cache entry: %q", a1)
	}
	if _, err := PreviewPath("", "F1", "u", "n.txt"); err == nil {
		t.Error("empty root should be an error")
	}
}

func TestPreviewerFetchCachesUnderRoot(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte("# hello"))
	}))
	defer srv.Close()
	root := filepath.Join(t.TempDir(), "previews")
	p := NewPreviewer(slackhttp.NewAuthResolver(nil), root)
	path, err := p.Fetch(context.Background(), srv.URL+"/notes.md", "F1", "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "F1", "notes.md"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "# hello" {
		t.Fatalf("body = %q, err = %v", body, err)
	}
	// Second fetch is a cache hit: same path, no request.
	again, err := p.Fetch(context.Background(), srv.URL+"/notes.md", "F1", "notes.md")
	if err != nil || again != path {
		t.Errorf("second fetch = %q, %v", again, err)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("server hit %d times, want 1", n)
	}
}

func TestReadHeadCaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, truncated, err := ReadHead(path, 4)
	if err != nil || string(data) != "0123" || !truncated {
		t.Errorf("ReadHead(4) = %q, %v, %v", data, truncated, err)
	}
	data, truncated, err = ReadHead(path, 10)
	if err != nil || string(data) != "0123456789" || truncated {
		t.Errorf("ReadHead(10) = %q, %v, %v", data, truncated, err)
	}
}
