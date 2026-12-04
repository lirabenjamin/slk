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

const previewOriginal = "# Notes\n\nfirst draft\n"

// fakeEditor wires an EditorService whose "editor" replaces the draft
// with edited (or leaves it alone when edited is ""), without a process.
func fakeEditor(app *App, edited string) {
	drafts := map[string]string{}
	app.SetComposeEditor([]string{"vim"})
	app.SetEditorService(core.NewEditorService(
		func(text string) (string, error) { drafts["d1"] = text; return "d1", nil },
		func(_ []string, path string, done func(error) core.Msg) core.Cmd {
			return func() core.Msg {
				if edited != "" {
					drafts[path] = edited
				}
				return done(nil)
			}
		},
		func(path string) (string, error) { s := drafts[path]; delete(drafts, path); return s, nil },
	))
}

// openPreviewOn opens the preview modal on notes.md, the attachment of
// a channel message with TS 2.0, via `p`.
func openPreviewOn(t *testing.T, app *App, data string, truncated bool) {
	t.Helper()
	app.focusedPanel = PanelMessages
	app.activeChannelID = "C1"
	att := fileAtt("notes.md")
	att.Mime = "text/markdown"
	app.messagepane.SetMessages([]messages.MessageItem{
		{TS: "2.0", Text: "x", Attachments: []messages.Attachment{att}},
	})
	app.setPreviewerForTest(func(context.Context, core.PreviewRequest) (core.PreviewFile, error) {
		return core.PreviewFile{Data: []byte(data), Truncated: truncated}, nil
	})
	msg := pressP(app)()
	_, cmd := app.Update(msg)
	app.Update(cmd())
	if app.mode != ModeFilePreview {
		t.Fatalf("mode = %v, want ModeFilePreview", app.mode)
	}
}

// pressE presses `e` in the preview and runs the editor round trip.
func pressE(app *App) tea.Cmd {
	cmd := app.handleKey(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if cmd == nil {
		return nil
	}
	_, next := app.Update(cmd())
	return next
}

type upload struct {
	channelID, threadTS string
	atts                []core.PendingAttachment
}

func recordUploads(app *App, err error) *[]upload {
	var got []upload
	app.setUploaderForTest(func(channelID, threadTS, _ string, atts []core.PendingAttachment) tea.Cmd {
		got = append(got, upload{channelID, threadTS, atts})
		return func() tea.Msg { return UploadResultMsg{Err: err} }
	})
	return &got
}

func TestPreviewEdit_ChangedFilePostsBackToThread(t *testing.T) {
	app := NewApp()
	uploads := recordUploads(app, nil)
	openPreviewOn(t, app, previewOriginal, false)
	fakeEditor(app, "# Notes\n\nsecond draft\n")

	pressE(app)
	if app.mode != ModeConfirm || !strings.Contains(app.confirmPrompt.View(), "Post edited notes.md?") {
		t.Fatalf("mode = %v, want the post-back prompt", app.mode)
	}
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil {
		t.Fatal("confirm returned no cmd")
	}
	app.Update(cmd())

	if len(*uploads) != 1 {
		t.Fatalf("uploads = %d, want 1", len(*uploads))
	}
	u := (*uploads)[0]
	if u.channelID != "C1" || u.threadTS != "2.0" {
		t.Errorf("posted to %s/%s, want C1 thread 2.0", u.channelID, u.threadTS)
	}
	if len(u.atts) != 1 || u.atts[0].Filename != "notes.md" || string(u.atts[0].Bytes) != "# Notes\n\nsecond draft\n" {
		t.Errorf("attachment = %+v", u.atts)
	}
	if view := app.statusbar.View(120); !strings.Contains(view, "Posted edited notes.md") {
		t.Errorf("no success toast: %q", view)
	}
	if app.mode != ModeNormal {
		t.Errorf("mode = %v after posting", app.mode)
	}
}

func TestPreviewEdit_UnchangedDoesNotPrompt(t *testing.T) {
	app := NewApp()
	uploads := recordUploads(app, nil)
	openPreviewOn(t, app, previewOriginal, false)
	fakeEditor(app, "")

	pressE(app)
	if app.mode != ModeFilePreview || !app.filePreview.IsVisible() {
		t.Errorf("mode = %v; preview should stay open on no changes", app.mode)
	}
	if len(*uploads) != 0 {
		t.Errorf("uploaded an unchanged file")
	}
}

func TestPreviewEdit_CancelDiscards(t *testing.T) {
	app := NewApp()
	uploads := recordUploads(app, nil)
	openPreviewOn(t, app, previewOriginal, false)
	fakeEditor(app, "changed\n")

	pressE(app)
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if cmd != nil {
		if msg := cmd(); msg != nil {
			app.Update(msg)
		}
	}
	if len(*uploads) != 0 || app.mode != ModeNormal {
		t.Errorf("uploads = %d mode = %v after cancel", len(*uploads), app.mode)
	}
}

func TestPreviewEdit_FailedUploadOffersRetry(t *testing.T) {
	app := NewApp()
	uploads := recordUploads(app, errors.New("not_in_channel"))
	openPreviewOn(t, app, previewOriginal, false)
	fakeEditor(app, "changed\n")

	pressE(app)
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	app.Update(cmd())
	if app.mode != ModeConfirm || !strings.Contains(app.confirmPrompt.View(), "Retry") {
		t.Fatalf("mode = %v, want a retry prompt", app.mode)
	}
	_, cmd = app.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	app.Update(cmd())
	if len(*uploads) != 2 || string((*uploads)[1].atts[0].Bytes) != "changed\n" {
		t.Errorf("retry did not resend the edit: %+v", *uploads)
	}
}

func TestPreviewEdit_TruncatedFileRefused(t *testing.T) {
	app := NewApp()
	openPreviewOn(t, app, previewOriginal, true)
	fakeEditor(app, "changed\n")
	if cmd := pressE(app); cmd != nil {
		cmd()
	}
	if app.mode != ModeFilePreview {
		t.Errorf("mode = %v; a truncated file must not open the editor", app.mode)
	}
}

func TestPreviewEdit_NoEditorConfigured(t *testing.T) {
	app := NewApp()
	openPreviewOn(t, app, previewOriginal, false)
	app.SetComposeEditor(nil)
	app.handleKey(tea.KeyPressMsg{Code: 'e', Text: "e"})
	// The message must show inside the modal: the status bar is
	// dimmed behind it.
	if view := app.filePreview.ViewOverlay(120, 30, ""); !strings.Contains(view, "No editor configured") {
		t.Errorf("no notice in the modal:\n%s", view)
	}
	app.handleKey(tea.KeyPressMsg{Code: 'j', Text: "j"})
	if view := app.filePreview.ViewOverlay(120, 30, ""); strings.Contains(view, "No editor configured") {
		t.Error("notice survived the next key")
	}
}

// In the thread pane the edit goes to the open thread.
func TestPreviewEdit_TargetFromThreadPane(t *testing.T) {
	app := NewApp()
	parent := messages.MessageItem{TS: "1.0", Text: "parent"}
	replies := []messages.MessageItem{
		{TS: "1.0", Text: "parent"},
		{TS: "2.0", Text: "x", Attachments: []messages.Attachment{fileAtt("t.md")}},
	}
	app.threadPanel.SetThread(parent, replies, "C9", "1.0")
	app.threadVisible = true
	app.focusedPanel = PanelThread
	for range replies {
		if sel := app.threadPanel.SelectedReply(); sel != nil && sel.TS == "2.0" {
			break
		}
		app.threadPanel.MoveDown()
	}
	msg, ok := pressP(app)().(PreviewFileMsg)
	if !ok || msg.Target != (previewTarget{ChannelID: "C9", ThreadTS: "1.0"}) {
		t.Errorf("target = %+v", msg.Target)
	}
}
