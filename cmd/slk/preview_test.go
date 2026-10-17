package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/filedl"
	"github.com/gammons/slk/internal/slackhttp"
)

func TestPreviewFileFetchesIntoCacheAndReadsHead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello world"))
	}))
	defer srv.Close()
	root := filepath.Join(t.TempDir(), "slk", "previews")
	fn := previewFile(filedl.NewPreviewer(slackhttp.NewAuthResolver(nil), root))

	got, err := fn(context.Background(), core.PreviewRequest{URL: srv.URL, FileID: "F1", Name: "a.txt", ReadMax: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Path, root+string(filepath.Separator)) {
		t.Errorf("path %q not under the preview cache %q", got.Path, root)
	}
	if string(got.Data) != "hello" || !got.Truncated {
		t.Errorf("data = %q truncated = %v", got.Data, got.Truncated)
	}

	// ReadMax 0 (PDF/HTML): path only.
	got, err = fn(context.Background(), core.PreviewRequest{URL: srv.URL, FileID: "F2", Name: "doc.pdf"})
	if err != nil || got.Data != nil || filepath.Base(got.Path) != "doc.pdf" {
		t.Errorf("got %+v, %v", got, err)
	}
}
