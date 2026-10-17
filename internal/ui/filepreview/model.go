// Package filepreview is the read-only modal that shows a text or
// Markdown file attachment (the `p` key) over the dimmed screen. The App
// fetches the file and hands over its bytes; the modal sanitizes them,
// wraps them to its width and scrolls them. Opening and closing it
// touches nothing outside the modal, so the panes behind it come back
// exactly as they were.
package filepreview

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/muesli/reflow/truncate"

	"github.com/gammons/slk/internal/bubbles/chrome"
	"github.com/gammons/slk/internal/bubbles/scrollbar"
	"github.com/gammons/slk/internal/ui/messages"
	"github.com/gammons/slk/internal/ui/overlay"
	"github.com/gammons/slk/internal/ui/styles"
)

var _ interface {
	chrome.Dialog
	chrome.Boxed
} = (*Model)(nil)

// lineKind is how a wrapped line is styled.
type lineKind int

const (
	kindText lineKind = iota
	kindHeading
	kindCode
	kindQuote
	kindNote // the "file truncated" trailer
)

type line struct {
	text string
	kind lineKind
}

// Model is the file-preview overlay state.
type Model struct {
	visible   bool
	title     string
	src       []line // sanitized source lines, classified, unwrapped
	truncated bool

	// wrapped caches src wrapped to wrapWidth; rebuilt when the box
	// width changes.
	wrapped   []line
	wrapWidth int

	offset  int // first visible wrapped line
	page    int // visible rows at the last render (0 before it)
	maxOff  int // last computed maximum offset
	pending bool
	notice  string // shown in place of the footer until the next key
}

// New creates a hidden modal.
func New() *Model { return &Model{} }

// Open shows text under title. markdown styles headings, fenced code
// and quotes; truncated appends a note that only the head is shown.
// Scroll resets to the top.
func (m *Model) Open(title, text string, markdown, truncated bool) {
	m.visible = true
	m.title = title
	m.src = classify(text, markdown)
	m.truncated = truncated
	if truncated {
		m.src = append(m.src, line{}, line{text: "… file truncated; press d to download it in full", kind: kindNote})
	}
	m.wrapped, m.wrapWidth = nil, 0
	m.offset, m.page, m.maxOff = 0, 0, 0
	m.pending = false
}

// Close hides the modal and drops its contents.
func (m *Model) Close() {
	*m = Model{}
}

// SetNotice shows text in the footer, in the warning colour, until the
// next key. The status bar is dimmed behind the modal, so messages about
// the modal's own actions go here.
func (m *Model) SetNotice(text string) { m.notice = text }

// IsVisible reports whether the modal is showing.
func (m *Model) IsVisible() bool { return m.visible }

// Offset is the first visible wrapped line (for tests).
func (m *Model) Offset() int { return m.offset }

// HandleKey processes a key: esc/q close; j/k and up/down scroll a
// line, pgup/pgdown (and space / b) a page, ctrl+d/ctrl+u half a page,
// gg/home the top and G/end the bottom. Before the first render the
// page size is unknown, so scrolling is inert.
func (m *Model) HandleKey(keyStr string) {
	m.notice = ""
	if m.pending {
		m.pending = false
		if keyStr == "g" {
			m.offset = 0
			return
		}
	}
	half := max(m.page/2, 1)
	switch keyStr {
	case "esc", "escape", "q":
		m.Close()
	case "up", "k":
		m.scroll(-1)
	case "down", "j":
		m.scroll(1)
	case "pgup", "b":
		m.scroll(-max(m.page, 1))
	case "pgdown", "space", " ":
		m.scroll(max(m.page, 1))
	case "ctrl+u":
		m.scroll(-half)
	case "ctrl+d":
		m.scroll(half)
	case "g":
		m.pending = true
	case "home":
		m.offset = 0
	case "G", "end":
		m.offset = m.maxOff
	}
}

func (m *Model) scroll(n int) {
	m.offset = min(max(m.offset+n, 0), m.maxOff)
}

// Sanitize turns raw file bytes into displayable text: invalid UTF-8
// becomes U+FFFD, CRLF and lone CR become LF, tabs expand to four
// spaces and every other control character (including ESC, so a file
// cannot drive the terminal) becomes U+FFFD. binary reports a NUL byte
// in the first 8 KiB, the usual test for a non-text file.
func Sanitize(data []byte) (text string, binary bool) {
	if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
		return "", true
	}
	s := strings.ToValidUTF8(string(data), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	s = strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return '�'
		}
		return r
	}, s)
	return s, false
}

// classify splits text into lines and, for Markdown, tags headings,
// fenced code blocks and block quotes.
func classify(text string, markdown bool) []line {
	raw := strings.Split(strings.TrimRight(text, "\n"), "\n")
	out := make([]line, len(raw))
	inFence := false
	for i, s := range raw {
		k := kindText
		if markdown {
			trimmed := strings.TrimSpace(s)
			switch {
			case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
				inFence = !inFence
				k = kindCode
			case inFence:
				k = kindCode
			case strings.HasPrefix(trimmed, "#"):
				k = kindHeading
			case strings.HasPrefix(trimmed, ">"):
				k = kindQuote
			}
		}
		out[i] = line{text: s, kind: k}
	}
	return out
}

// wrap returns src wrapped to width, from cache when width is unchanged.
func (m *Model) wrap(width int) []line {
	if m.wrapped != nil && m.wrapWidth == width {
		return m.wrapped
	}
	out := make([]line, 0, len(m.src))
	for _, l := range m.src {
		for _, piece := range strings.Split(messages.WordWrap(l.text, width), "\n") {
			out = append(out, line{text: piece, kind: l.kind})
		}
	}
	m.wrapped, m.wrapWidth = out, width
	return out
}

// ViewOverlay composites the modal onto background; background comes
// back unchanged while the modal is hidden.
func (m *Model) ViewOverlay(termWidth, termHeight int, background string) string {
	if !m.visible {
		return background
	}
	result := overlay.DimmedOverlay(termWidth, termHeight, background, m.renderBox(termWidth, termHeight), 0.5)
	lines := strings.Split(result, "\n")
	if len(lines) > termHeight {
		lines = lines[:termHeight]
	}
	return strings.Join(lines, "\n")
}

// BoxSize is the rendered box's outer size, for the click router.
func (m *Model) BoxSize(termWidth, termHeight int) (int, int) {
	box := m.renderBox(termWidth, termHeight)
	return lipgloss.Width(box), lipgloss.Height(box)
}

// geometry is the box's outer width and the number of body rows.
func geometry(termWidth, termHeight int) (outer, rows int) {
	outer = min(max(termWidth*9/10, 30), 120, max(termWidth-2, 10))
	// Border (2), padding (2), title, blank, blank, footer.
	rows = max(termHeight-10, 3)
	return outer, rows
}

func (m *Model) renderBox(termWidth, termHeight int) string {
	s := messages.ChromeStyles()
	outer, rows := geometry(termWidth, termHeight)
	inner := outer - 4           // border + padding
	textWidth := max(inner-1, 1) // last column is the scrollbar gutter

	all := m.wrap(textWidth)
	m.page = rows
	m.maxOff = max(len(all)-rows, 0)
	m.offset = min(m.offset, m.maxOff)
	end := min(m.offset+rows, len(all))

	bg := styles.Background
	base := lipgloss.NewStyle().Background(bg).Width(inner)
	styleFor := map[lineKind]lipgloss.Style{
		kindText:    base.Foreground(styles.TextPrimary),
		kindHeading: base.Foreground(styles.Primary).Bold(true),
		kindCode:    base.Foreground(styles.Accent),
		kindQuote:   base.Foreground(styles.TextMuted).Italic(true),
		kindNote:    base.Foreground(styles.Warning).Italic(true),
	}
	body := make([]string, 0, rows)
	for _, l := range all[m.offset:end] {
		body = append(body, styleFor[l.kind].Render(l.text))
	}
	body = scrollbar.Overlay(body, inner, len(all), m.offset, len(body), bg, styles.Border, styles.Primary)

	pos := fmt.Sprintf("%d–%d of %d", min(m.offset+1, len(all)), end, len(all))
	footer := "j/k scroll  pgup/pgdn page  gg/G top/bottom  e edit  esc close   " + pos
	if lipgloss.Width(footer) > inner {
		// Narrow terminal: keep the close hint rather than truncate it.
		footer = "j/k scroll  e edit  esc close   " + pos
	}
	return chrome.Frame{
		Title:  fit(m.title, inner),
		Body:   body,
		Footer: m.renderFooter(s.Footer, footer, inner),
	}.Render(s, outer)
}

// fit truncates s with an ellipsis so a long file name cannot wrap.
func fit(s string, width int) string {
	if width <= 0 || lipgloss.Width(s) <= width {
		return s
	}
	return truncate.StringWithTail(s, uint(width), "…")
}

// renderFooter is the key hints, or the pending notice instead.
func (m *Model) renderFooter(hint lipgloss.Style, footer string, inner int) string {
	if m.notice != "" {
		return hint.Foreground(styles.Warning).Render(fit(m.notice, inner))
	}
	return hint.Render(fit(footer, inner))
}
