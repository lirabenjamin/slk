// internal/ui/preview_edit.go
//
// `e` in the file preview: edit the previewed text or Markdown file in
// the external editor ($VISUAL / $EDITOR / compose.editor, as Ctrl+E),
// then, when it changed, offer to post the edited copy to the original
// message's thread as a new upload under the same name. Slack has no
// in-place file edit, so the original stays; the repost becomes the
// latest version in the thread, and `p` on it fetches it fresh.
package ui

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/core"
)

// previewEditFinishedMsg reports the editor exiting on a preview's
// temp copy at Path.
type previewEditFinishedMsg struct {
	src  *previewSource
	path string
	err  error
}

// previewRepostedMsg is the result of posting an edited preview back.
type previewRepostedMsg struct {
	src    *previewSource
	edited []byte
	err    error
}

// editFilePreview opens the previewed file in the external editor.
// Only a file shown in full can be edited: posting back a truncated
// head would replace the file with its first MiB.
func (a *App) editFilePreview() tea.Cmd {
	src := a.filePreviewSrc
	if src == nil {
		return nil
	}
	if src.truncated {
		a.filePreview.SetNotice(src.att.Name + " is too large to edit here (press d to download)")
		return nil
	}
	if len(a.composeEditor) == 0 {
		a.filePreview.SetNotice("No editor configured: set $VISUAL or $EDITOR, or compose.editor in config.toml")
		return nil
	}
	path, err := a.editor.WriteDraft(string(src.raw))
	if err != nil {
		a.filePreview.SetNotice("Could not open editor: " + err.Error())
		return nil
	}
	return teaCmd(a.editor.Edit(a.composeEditor, path, func(err error) core.Msg {
		return previewEditFinishedMsg{src: src, path: path, err: err}
	}))
}

// finishPreviewEdit reads the edited copy back. Unchanged, the preview
// stays open as it was; changed, a prompt offers to post it.
func (a *App) finishPreviewEdit(m previewEditFinishedMsg) tea.Cmd {
	// As for Ctrl+E: an exit code means the editor ran, so trust the
	// file; any other error means it never started.
	var exitErr interface{ ExitCode() int }
	launchFailed := m.err != nil && !errors.As(m.err, &exitErr)
	content, readErr := a.editor.TakeDraft(m.path)
	if launchFailed {
		return toastWithClear(a, "Could not open editor: "+m.err.Error(), 4*time.Second)
	}
	if readErr != nil {
		return toastWithClear(a, "Editor: could not read the file back: "+readErr.Error(), 3*time.Second)
	}
	edited := []byte(content)
	if string(edited) == string(m.src.raw) {
		if a.filePreview.IsVisible() {
			a.filePreview.SetNotice("No changes to " + m.src.att.Name)
			return nil
		}
		return toastWithClear(a, "No changes to "+m.src.att.Name, 2*time.Second)
	}
	return a.confirmPreviewRepost(m.src, edited, "")
}

// confirmPreviewRepost asks before posting edited as a new upload of
// src's file. failure, when set, is the previous attempt's error.
// Cancel discards the edit.
func (a *App) confirmPreviewRepost(src *previewSource, edited []byte, failure string) tea.Cmd {
	if src.target.ChannelID == "" || a.files == nil {
		return toastWithClear(a, "Cannot post "+src.att.Name+": no conversation", 3*time.Second)
	}
	// The modal is not reopened behind the prompt: ModeConfirm returns
	// to ModeNormal when it closes.
	a.filePreview.Close()
	a.filePreviewSrc = nil
	title := "Post edited " + src.att.Name + "?"
	body := "Uploads the edited file to the thread as a new attachment; the original stays. Cancel discards the edit."
	if failure != "" {
		title = "Upload failed. Retry posting " + src.att.Name + "?"
		body = failure + "\n\nCancel discards the edit."
	}
	files := a.files
	a.openConfirmPrompt(title, body, func() tea.Msg {
		res := files.Upload(src.target.ChannelID, src.target.ThreadTS, "", []core.PendingAttachment{{
			Filename: src.att.Name,
			Bytes:    edited,
			Mime:     src.att.Mime,
			Size:     int64(len(edited)),
		}})
		var err error
		switch r := runCoreCmd(res).(type) {
		case UploadResultMsg:
			err = r.Err
		default:
			err = errors.New("no active workspace")
		}
		return previewRepostedMsg{src: src, edited: edited, err: err}
	})
	return nil
}

// runCoreCmd runs c in place (already off the Update goroutine).
func runCoreCmd(c core.Cmd) core.Msg {
	if c == nil {
		return nil
	}
	return c()
}

// afterPreviewRepost reports the upload, re-asking on failure so the
// edit is not lost.
func (a *App) afterPreviewRepost(m previewRepostedMsg) tea.Cmd {
	if m.err != nil {
		if a.mode != ModeNormal {
			return toastWithClear(a, "Upload of "+m.src.att.Name+" failed: "+truncateReason(m.err.Error(), 40), 4*time.Second)
		}
		return a.confirmPreviewRepost(m.src, m.edited, truncateReason(m.err.Error(), 80))
	}
	return toastWithClear(a, fmt.Sprintf("Posted edited %s (%s)", m.src.att.Name, humanSize(int64(len(m.edited)))), 3*time.Second)
}
