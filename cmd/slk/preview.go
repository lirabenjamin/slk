package main

import (
	"context"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/filedl"
)

// previewFile adapts a filedl.Previewer to FileService.Preview: fetch
// the file into the preview cache, then read back its head when the
// request asks for it.
func previewFile(p *filedl.Previewer) func(ctx context.Context, req core.PreviewRequest) (core.PreviewFile, error) {
	return func(ctx context.Context, req core.PreviewRequest) (core.PreviewFile, error) {
		path, err := p.Fetch(ctx, req.URL, req.FileID, req.Name)
		if err != nil {
			return core.PreviewFile{}, err
		}
		out := core.PreviewFile{Path: path}
		if req.ReadMax > 0 {
			out.Data, out.Truncated, err = filedl.ReadHead(path, req.ReadMax)
			if err != nil {
				return core.PreviewFile{}, err
			}
		}
		return out, nil
	}
}
