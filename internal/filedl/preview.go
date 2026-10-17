package filedl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gammons/slk/internal/slackhttp"
)

// Previewer fetches auth-gated Slack files into a preview cache
// (root/<key>/<name>, root normally being <cache>/slk/previews) for the
// in-app preview, as opposed to Downloader's user-facing download
// directory. A file already in the cache is not fetched again. Safe for
// concurrent use.
type Previewer struct {
	resolver *slackhttp.AuthResolver
	root     string
}

// NewPreviewer creates a Previewer that authenticates via resolver and
// caches under root (created on first use).
func NewPreviewer(resolver *slackhttp.AuthResolver, root string) *Previewer {
	return &Previewer{resolver: resolver, root: root}
}

// Fetch returns the cached path of the file at rawURL, downloading it
// first when it is not cached yet. fileID (Slack's file ID; may be
// empty) keys the cache entry, name is the file's display name.
func (p *Previewer) Fetch(ctx context.Context, rawURL, fileID, name string) (string, error) {
	path, err := PreviewPath(p.root, fileID, rawURL, name)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
		return path, nil
	}
	// The entry's own directory is empty unless an earlier fetch was
	// interrupted, so Download's collision-free write lands on path.
	return New(p.resolver, filepath.Dir(path)).Download(ctx, rawURL, name)
}

// PreviewPath is where Previewer caches a file: root/<key>/<name>. key
// is fileID when it is a plain Slack ID, otherwise a hash of rawURL;
// name is sanitized like a download's. The result is always inside
// root: neither a hostile name nor a hostile ID can climb out of it.
func PreviewPath(root, fileID, rawURL, name string) (string, error) {
	if root == "" {
		return "", errors.New("no preview cache directory")
	}
	root = filepath.Clean(root)
	path := filepath.Join(root, previewKey(fileID, rawURL), sanitizeName(name))
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("preview path for %q escapes the cache", name)
	}
	return path, nil
}

// previewKey names a file's cache directory: its Slack file ID when
// that is made only of [A-Za-z0-9_-], else the first 16 hex digits of
// the SHA-256 of its URL.
func previewKey(fileID, rawURL string) string {
	if fileID != "" && strings.IndexFunc(fileID, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) < 0 {
		return fileID
	}
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:8])
}

// ReadHead returns at most max bytes from the start of the file at
// path, and whether the file holds more than that.
func ReadHead(path string, max int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > max {
		return data[:max], true, nil
	}
	return data, false, nil
}
