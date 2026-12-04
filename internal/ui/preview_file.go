// internal/ui/preview_file.go
//
// The `p` keybinding: preview a file attachment without saving it to
// the download directory. Text and Markdown are fetched into the
// preview cache and shown in the filepreview modal; PDF and HTML are
// fetched into the same cache and handed to the OS default viewer;
// images keep their own preview (O/v), which `p` falls back to for a
// message that has images but no files. `d` (download to the download
// directory) is a separate path and is not affected.
package ui

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ui/filepreview"
	"github.com/gammons/slk/internal/ui/linkpicker"
	"github.com/gammons/slk/internal/ui/messages"
)

const (
	// previewReadMax is how much of a text file the modal shows.
	previewReadMax = 1 << 20
	// previewFetchMax refuses to fetch a text file whose Slack-reported
	// size is larger than this just to show its first MiB.
	previewFetchMax = 20 << 20
)

// fileKind is what `p` does with a file.
type fileKind int

const (
	fileKindUnsupported fileKind = iota
	fileKindText                 // filepreview modal, raw text
	fileKindMarkdown             // filepreview modal, Markdown styling
	fileKindExternal             // OS default viewer (PDF, HTML)
	fileKindImage                // the image preview (O/v)
)

// previewTextExts are extensions shown as plain text whatever their
// MIME type says (Slack reports many of them as application/octet-stream).
var previewTextExts = map[string]bool{
	".txt": true, ".text": true, ".log": true, ".csv": true, ".tsv": true,
	".json": true, ".jsonl": true, ".ndjson": true, ".yaml": true, ".yml": true,
	".toml": true, ".ini": true, ".cfg": true, ".conf": true, ".env": true,
	".xml": true, ".rst": true, ".tex": true, ".diff": true, ".patch": true,
	".sql": true, ".sh": true, ".go": true, ".py": true, ".js": true,
	".ts": true, ".rb": true, ".rs": true, ".java": true, ".c": true,
	".h": true, ".cpp": true, ".css": true, ".r": true,
}

var previewMarkdownExts = map[string]bool{".md": true, ".markdown": true, ".mdown": true, ".mkd": true}

var previewImageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true}

// classifyPreview decides what `p` does with a file, from its name's
// extension and its MIME type. The extension wins where they disagree,
// because Slack labels Markdown and many text formats text/plain or
// application/octet-stream; the MIME type covers names without one.
func classifyPreview(name, mime string) fileKind {
	ext := strings.ToLower(filepath.Ext(name))
	mt := strings.ToLower(strings.TrimSpace(mime))
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = strings.TrimSpace(mt[:i])
	}
	switch {
	case previewMarkdownExts[ext] || mt == "text/markdown" || mt == "text/x-markdown":
		return fileKindMarkdown
	case ext == ".pdf" || mt == "application/pdf":
		return fileKindExternal
	case ext == ".html" || ext == ".htm" || ext == ".xhtml" || mt == "text/html" || mt == "application/xhtml+xml":
		return fileKindExternal
	case previewImageExts[ext] || strings.HasPrefix(mt, "image/"):
		return fileKindImage
	case previewTextExts[ext] || strings.HasPrefix(mt, "text/"):
		return fileKindText
	case mt == "application/json" || mt == "application/xml" || mt == "application/x-yaml" ||
		mt == "application/yaml" || mt == "application/x-sh" || mt == "application/javascript":
		return fileKindText
	}
	return fileKindUnsupported
}

// filePreviewLoadedMsg is a text or Markdown file fetched for the
// filepreview modal (or the error fetching it).
type filePreviewLoadedMsg struct {
	att    messages.Attachment
	kind   fileKind
	target previewTarget
	file   core.PreviewFile
	err    error
}

// previewTarget is the conversation an edited preview is posted back
// to: the thread of the message carrying the attachment.
type previewTarget struct {
	ChannelID string
	ThreadTS  string
}

// previewSource is the file the filepreview modal shows: what `e`
// edits, and where it posts the result.
type previewSource struct {
	att       messages.Attachment
	kind      fileKind
	target    previewTarget
	raw       []byte
	truncated bool
}

// previewFilesOfSelected implements the `p` keybinding on the selected
// message of the focused pane: one file previews directly, several
// open the picker, and a message with only images opens the image
// preview, exactly as O/v would.
func (a *App) previewFilesOfSelected() tea.Cmd {
	p, channelID, ok := a.focusedContentPane()
	if !ok {
		return nil
	}
	msg, ok := p.SelectedMessage()
	if !ok {
		return nil
	}
	// Edits go back to the message's thread: the open thread in the
	// thread pane, else the message's own thread (started if need be).
	target := previewTarget{ChannelID: channelID, ThreadTS: msg.ThreadTS}
	if a.focusedPanel == PanelThread {
		target.ThreadTS = a.threadPanel.ThreadTS()
	}
	if target.ThreadTS == "" {
		target.ThreadTS = msg.TS
	}
	var files []messages.Attachment
	for _, att := range msg.Attachments {
		if att.Kind == "file" && att.DownloadURL != "" {
			files = append(files, att)
		}
	}
	switch len(files) {
	case 0:
		if cmd := a.openImagePreviewOfSelected(); cmd != nil {
			return cmd
		}
		return toastCmd("No files in message")
	case 1:
		att := files[0]
		return func() tea.Msg { return PreviewFileMsg{Attachment: att, Target: target} }
	default:
		items := make([]linkpicker.Item, len(files))
		for i, f := range files {
			var detail string
			if f.Size > 0 {
				detail = humanSize(f.Size)
			}
			items[i] = linkpicker.Item{Label: f.Name, Detail: detail}
		}
		a.pickerKind = "previews"
		a.pickerFiles = files
		a.pickerTarget = target
		a.linkPicker.Open("Preview file", items)
		a.SetMode(ModeLinkPicker)
		return nil
	}
}

// reducePreviewFiles routes PreviewFileMsg (from `p` or the picker)
// and the fetched text it leads to.
var reducePreviewFiles reducerFunc = func(a *App, msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case PreviewFileMsg:
		return a.startFilePreview(m.Attachment, m.Target), true
	case filePreviewLoadedMsg:
		return a.showFilePreview(m), true
	case previewEditFinishedMsg:
		return a.finishPreviewEdit(m), true
	case previewRepostedMsg:
		return a.afterPreviewRepost(m), true
	}
	return nil, false
}

// startFilePreview decides what to do with att and starts its fetch.
func (a *App) startFilePreview(att messages.Attachment, target previewTarget) tea.Cmd {
	kind := classifyPreview(att.Name, att.Mime)
	switch kind {
	case fileKindImage:
		return toastWithClear(a, "Images preview with O/v", 3*time.Second)
	case fileKindUnsupported:
		return toastWithClear(a, "Can't preview "+att.Name+" (press d to download)", 3*time.Second)
	case fileKindText, fileKindMarkdown:
		if att.Size > previewFetchMax {
			return toastWithClear(a, att.Name+" is too large to preview (press d to download)", 3*time.Second)
		}
		toastUntilReplaced(a, "Loading "+att.Name+"…")
		return a.fetchTextPreviewCmd(att, kind, target)
	default: // fileKindExternal
		toastUntilReplaced(a, "Opening "+att.Name+"…")
		return a.openExternalPreviewCmd(att)
	}
}

// previewRequest is the FileService.Preview request for att.
func previewRequest(att messages.Attachment, readMax int64) core.PreviewRequest {
	return core.PreviewRequest{URL: att.DownloadURL, FileID: att.FileID, Name: att.Name, ReadMax: readMax}
}

// fetchTextPreviewCmd fetches att into the preview cache and reads its
// head back as a filePreviewLoadedMsg.
func (a *App) fetchTextPreviewCmd(att messages.Attachment, kind fileKind, target previewTarget) tea.Cmd {
	files := a.files
	return func() tea.Msg {
		if files == nil {
			return ToastMsg{Text: "File previews unavailable"}
		}
		f, err := files.Preview(context.Background(), previewRequest(att, previewReadMax))
		return filePreviewLoadedMsg{att: att, kind: kind, target: target, file: f, err: err}
	}
}

// openExternalPreviewCmd fetches att into the preview cache and hands
// it to the OS default viewer (DesktopService.Open).
func (a *App) openExternalPreviewCmd(att messages.Attachment) tea.Cmd {
	files, desktop := a.files, a.desktop
	return func() tea.Msg {
		if files == nil {
			return ToastMsg{Text: "File previews unavailable"}
		}
		f, err := files.Preview(context.Background(), previewRequest(att, 0))
		if err != nil {
			log.Printf("file preview fetch failed: %v", err)
			return ToastMsg{Text: "Preview failed: " + att.Name}
		}
		if err := desktop.Open(f.Path); err != nil {
			log.Printf("file preview open failed: %v", err)
			return ToastMsg{Text: "Failed to open " + att.Name}
		}
		return ToastMsg{Text: "Opened " + att.Name}
	}
}

// showFilePreview opens the modal on fetched text. It does not open
// over another mode the user moved to while the fetch ran.
func (a *App) showFilePreview(m filePreviewLoadedMsg) tea.Cmd {
	name := m.att.Name
	if m.err != nil {
		log.Printf("file preview fetch failed: %v", m.err)
		return toastWithClear(a, "Preview failed: "+name, 3*time.Second)
	}
	text, binary := filepreview.Sanitize(m.file.Data)
	if binary {
		return toastWithClear(a, name+" is not a text file (press d to download)", 3*time.Second)
	}
	if a.mode != ModeNormal {
		return toastWithClear(a, "Preview of "+name+" ready: press p again", 3*time.Second)
	}
	a.filePreviewSrc = &previewSource{att: m.att, kind: m.kind, target: m.target, raw: m.file.Data, truncated: m.file.Truncated}
	a.openFilePreviewModal(text)
	toastUntilReplaced(a, "") // the "Loading …" toast startFilePreview left
	return nil
}

// openFilePreviewModal shows text, the contents of a.filePreviewSrc.
func (a *App) openFilePreviewModal(text string) {
	src := a.filePreviewSrc
	title := src.att.Name
	if src.att.Size > 0 {
		title += "  (" + humanSize(src.att.Size) + ")"
	}
	a.filePreview.Open(title, text, src.kind == fileKindMarkdown, src.truncated)
	a.SetMode(ModeFilePreview)
}

// handleFilePreviewMode forwards keys to the filepreview modal (`e`
// edits the file instead) and returns to Normal mode once it closes. Nothing else changes, so the
// panes, selection, scroll and focus behind it are as they were.
func handleFilePreviewMode(a *App, msg tea.KeyMsg) tea.Cmd {
	keyStr := msg.String()
	if keyStr == "e" {
		return a.editFilePreview()
	}
	switch msg.Key().Code {
	case tea.KeyEscape:
		keyStr = "esc"
	case tea.KeyUp:
		keyStr = "up"
	case tea.KeyDown:
		keyStr = "down"
	case tea.KeyPgUp:
		keyStr = "pgup"
	case tea.KeyPgDown:
		keyStr = "pgdown"
	case tea.KeyHome:
		keyStr = "home"
	case tea.KeyEnd:
		keyStr = "end"
	}
	a.filePreview.HandleKey(keyStr)
	if !a.filePreview.IsVisible() {
		a.filePreviewSrc = nil
		a.SetMode(ModeNormal)
	}
	return nil
}
