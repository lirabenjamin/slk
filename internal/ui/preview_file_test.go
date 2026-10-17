package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ui/messages"
)

func pressP(app *App) tea.Cmd {
	return app.handleNormalMode(tea.KeyPressMsg{Code: 'p', Text: "p"})
}

func TestClassifyPreview(t *testing.T) {
	cases := []struct {
		name, mime string
		want       fileKind
	}{
		{"notes.md", "text/plain", fileKindMarkdown},
		{"README.MARKDOWN", "", fileKindMarkdown},
		{"notes", "text/markdown; charset=utf-8", fileKindMarkdown},
		{"a.txt", "text/plain", fileKindText},
		{"data.json", "application/octet-stream", fileKindText},
		{"plain", "text/plain", fileKindText},
		{"report.pdf", "application/octet-stream", fileKindExternal},
		{"doc", "application/pdf", fileKindExternal},
		{"page.html", "text/html", fileKindExternal},
		{"page", "text/html", fileKindExternal},
		{"shot.png", "image/png", fileKindImage},
		{"deck.pptx", "application/vnd.openxmlformats", fileKindUnsupported},
		{"archive.zip", "application/zip", fileKindUnsupported},
	}
	for _, c := range cases {
		if got := classifyPreview(c.name, c.mime); got != c.want {
			t.Errorf("classifyPreview(%q, %q) = %v, want %v", c.name, c.mime, got, c.want)
		}
	}
}

func TestPreviewKey_SingleFile_DispatchesPreviewFileMsg(t *testing.T) {
	app := NewApp()
	app.focusedPanel = PanelMessages
	app.messagepane.SetMessages([]messages.MessageItem{
		{TS: "1.0", Text: "x", Attachments: []messages.Attachment{fileAtt("notes.md")}},
	})
	cmd := pressP(app)
	if cmd == nil {
		t.Fatal("expected cmd")
	}
	msg, ok := cmd().(PreviewFileMsg)
	if !ok || msg.Attachment.Name != "notes.md" {
		t.Fatalf("got %#v, want PreviewFileMsg for notes.md", cmd())
	}
	if app.mode != ModeNormal {
		t.Errorf("mode = %v, want ModeNormal", app.mode)
	}
}

func TestPreviewKey_MultipleFiles_PickerDispatchesPreviewFileMsg(t *testing.T) {
	app := NewApp()
	app.focusedPanel = PanelMessages
	app.messagepane.SetMessages([]messages.MessageItem{
		{TS: "1.0", Text: "x", Attachments: []messages.Attachment{fileAtt("a.txt"), fileAtt("b.pdf")}},
	})
	if cmd := pressP(app); cmd != nil {
		t.Fatalf("expected nil cmd (picker opens), got %#v", cmd())
	}
	if app.mode != ModeLinkPicker || app.linkPicker.Title() != "Preview file" {
		t.Fatalf("mode = %v title = %q", app.mode, app.linkPicker.Title())
	}
	app.handleKey(tea.KeyPressMsg{Code: 'j', Text: "j"})
	cmd := app.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected cmd from enter")
	}
	msg, ok := cmd().(PreviewFileMsg)
	if !ok || msg.Attachment.Name != "b.pdf" {
		t.Fatalf("got %#v, want PreviewFileMsg for b.pdf", cmd())
	}
	if app.pickerKind != "" || app.pickerFiles != nil {
		t.Errorf("picker state not reset: kind=%q files=%v", app.pickerKind, app.pickerFiles)
	}
}

// `d` stays a download: the preview path must not take it over.
func TestDownloadKey_UnchangedByPreview(t *testing.T) {
	app := NewApp()
	app.focusedPanel = PanelMessages
	app.messagepane.SetMessages([]messages.MessageItem{
		{TS: "1.0", Text: "x", Attachments: []messages.Attachment{fileAtt("notes.md")}},
	})
	if _, ok := pressD(app)().(DownloadFileMsg); !ok {
		t.Error("d no longer dispatches DownloadFileMsg")
	}
}

func TestPreviewKey_NoFiles_Toasts(t *testing.T) {
	app := NewApp()
	app.focusedPanel = PanelMessages
	app.messagepane.SetMessages([]messages.MessageItem{{TS: "1.0", Text: "plain"}})
	cmd := pressP(app)
	if cmd == nil {
		t.Fatal("expected cmd")
	}
	if m, ok := cmd().(ToastMsg); !ok || m.Text != "No files in message" {
		t.Errorf("got %#v", cmd())
	}
}

// runPreview feeds PreviewFileMsg through Update and, when it returns a
// fetch, runs it and feeds the result back, as bubbletea would.
func runPreview(t *testing.T, app *App, att messages.Attachment) tea.Msg {
	t.Helper()
	_, cmd := app.Update(PreviewFileMsg{Attachment: att})
	if cmd == nil {
		return nil
	}
	out := cmd()
	if loaded, ok := out.(filePreviewLoadedMsg); ok {
		_, cmd = app.Update(loaded)
		if cmd != nil {
			return cmd()
		}
		return nil
	}
	return out
}

func TestPreviewText_OpensModalAndRestoresSelection(t *testing.T) {
	app := NewApp()
	app.focusedPanel = PanelMessages
	att := fileAtt("notes.md")
	att.FileID = "F123"
	app.messagepane.SetMessages([]messages.MessageItem{
		{TS: "1.0", Text: "first"},
		{TS: "2.0", Text: "x", Attachments: []messages.Attachment{att}},
		{TS: "3.0", Text: "last"},
	})
	app.messagepane.MoveUp() // select the attachment message
	wantSel := app.messagepane.SelectedIndex()

	var got core.PreviewRequest
	app.setPreviewerForTest(func(_ context.Context, req core.PreviewRequest) (core.PreviewFile, error) {
		got = req
		return core.PreviewFile{Path: "/cache/slk/previews/F123/notes.md", Data: []byte("# Title\n\nbody\x1b[31m\n")}, nil
	})
	runPreview(t, app, att)

	if got.FileID != "F123" || got.Name != "notes.md" || got.URL != att.DownloadURL || got.ReadMax != previewReadMax {
		t.Errorf("preview request = %+v", got)
	}
	if app.mode != ModeFilePreview || !app.filePreview.IsVisible() {
		t.Fatalf("mode = %v visible = %v, want the preview modal", app.mode, app.filePreview.IsVisible())
	}

	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if app.mode != ModeNormal || app.filePreview.IsVisible() {
		t.Fatalf("mode = %v visible = %v after esc", app.mode, app.filePreview.IsVisible())
	}
	if app.focusedPanel != PanelMessages || app.messagepane.SelectedIndex() != wantSel {
		t.Errorf("selection moved: panel=%v index=%d, want %d", app.focusedPanel, app.messagepane.SelectedIndex(), wantSel)
	}
}

func TestPreviewText_FetchErrorToasts(t *testing.T) {
	app := NewApp()
	app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
		return core.PreviewFile{}, errors.New("403")
	})
	runPreview(t, app, fileAtt("a.txt"))
	if app.mode != ModeNormal || app.filePreview.IsVisible() {
		t.Errorf("modal opened on a failed fetch")
	}
	if view := app.statusbar.View(120); !strings.Contains(view, "Preview failed: a.txt") {
		t.Errorf("expected a 'Preview failed' toast; got %q", view)
	}
}

func TestPreviewText_BinaryContentIsRefused(t *testing.T) {
	app := NewApp()
	app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
		return core.PreviewFile{Data: []byte("PK\x03\x04\x00\x00")}, nil
	})
	runPreview(t, app, fileAtt("data.txt"))
	if app.filePreview.IsVisible() {
		t.Error("modal opened on binary content")
	}
}

// A fetch that finishes after the user opened another modal must not
// stack the preview over it.
func TestPreviewText_DoesNotOpenOverAnotherMode(t *testing.T) {
	app := NewApp()
	app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
		return core.PreviewFile{Data: []byte("hi")}, nil
	})
	_, cmd := app.Update(PreviewFileMsg{Attachment: fileAtt("a.txt")})
	app.SetMode(ModeHelp)
	app.Update(cmd())
	if app.filePreview.IsVisible() || app.mode != ModeHelp {
		t.Errorf("preview opened over ModeHelp (mode now %v)", app.mode)
	}
}

func TestPreviewText_TooLargeIsNotFetched(t *testing.T) {
	app := NewApp()
	called := false
	app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
		called = true
		return core.PreviewFile{}, nil
	})
	att := fileAtt("huge.log")
	att.Size = previewFetchMax + 1
	runPreview(t, app, att)
	if called {
		t.Error("fetched a file over previewFetchMax")
	}
}

func TestPreviewExternal_OpensCachedPathInOSViewer(t *testing.T) {
	for _, name := range []string{"report.pdf", "page.html"} {
		app := NewApp()
		const cached = "/cache/slk/previews/F9/file"
		var req core.PreviewRequest
		app.setPreviewerForTest(func(_ context.Context, r core.PreviewRequest) (core.PreviewFile, error) {
			req = r
			return core.PreviewFile{Path: cached}, nil
		})
		var opened string
		app.setDesktopForTest(func(d *core.DesktopServiceFuncs) {
			d.Open = func(target string) error { opened = target; return nil }
		})
		out := runPreview(t, app, fileAtt(name))

		if req.ReadMax != 0 {
			t.Errorf("%s: ReadMax = %d, want 0 (path only)", name, req.ReadMax)
		}
		if opened != cached {
			t.Errorf("%s: opened %q, want the cached path %q", name, opened, cached)
		}
		if m, ok := out.(ToastMsg); !ok || m.Text != "Opened "+name {
			t.Errorf("%s: result = %#v", name, out)
		}
		if app.filePreview.IsVisible() {
			t.Errorf("%s: in-app modal opened for an external file", name)
		}
	}
}

func TestPreviewUnsupportedAndImage_NoFetch(t *testing.T) {
	for _, att := range []messages.Attachment{fileAtt("deck.pptx"), fileAtt("shot.png")} {
		app := NewApp()
		called := false
		app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
			called = true
			return core.PreviewFile{}, nil
		})
		runPreview(t, app, att)
		if called || app.filePreview.IsVisible() {
			t.Errorf("%s: fetched=%v modal=%v", att.Name, called, app.filePreview.IsVisible())
		}
	}
}

func TestPreviewNoFileService_Toasts(t *testing.T) {
	app := NewApp()
	out := runPreview(t, app, fileAtt("a.txt"))
	if m, ok := out.(ToastMsg); !ok || m.Text != "File previews unavailable" {
		t.Errorf("got %#v", out)
	}
}
