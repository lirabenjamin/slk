package filepreview

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func longText(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\n", i+1)
	}
	return b.String()
}

func TestSanitize(t *testing.T) {
	got, binary := Sanitize([]byte("a\r\nb\rc\td\x1b[31me\xff"))
	if binary {
		t.Fatal("text reported binary")
	}
	if want := "a\nb\nc    d�[31me�"; got != want {
		t.Errorf("Sanitize = %q, want %q", got, want)
	}
	if _, binary := Sanitize([]byte("PK\x03\x04\x00")); !binary {
		t.Error("NUL byte not reported binary")
	}
}

func TestClassifyMarkdown(t *testing.T) {
	src := classify("# Head\ntext\n> quote\n```\n# not a heading\n```\nafter", true)
	want := []lineKind{kindHeading, kindText, kindQuote, kindCode, kindCode, kindCode, kindText}
	if len(src) != len(want) {
		t.Fatalf("got %d lines, want %d", len(src), len(want))
	}
	for i, k := range want {
		if src[i].kind != k {
			t.Errorf("line %d (%q) kind = %v, want %v", i, src[i].text, src[i].kind, k)
		}
	}
	for _, l := range classify("# plain text keeps its hash", false) {
		if l.kind != kindText {
			t.Errorf("plain text classified as %v", l.kind)
		}
	}
}

func TestScrollKeys(t *testing.T) {
	m := New()
	m.Open("f.txt", longText(100), false, false)
	m.HandleKey("j")
	if m.Offset() != 0 {
		t.Fatalf("scrolled before the first render: offset %d", m.Offset())
	}
	_ = m.ViewOverlay(80, 30, "")
	page := m.page

	steps := []struct {
		key  string
		want int
	}{
		{"j", 1},
		{"down", 2},
		{"k", 1},
		{"pgdown", 1 + page},
		{"pgup", 1},
		{"ctrl+d", 1 + page/2},
		{"ctrl+u", 1},
		{"G", 100 - page},
		{"j", 100 - page}, // clamped at the bottom
		{"home", 0},
		{"k", 0}, // clamped at the top
		{"end", 100 - page},
	}
	for _, s := range steps {
		m.HandleKey(s.key)
		if m.Offset() != s.want {
			t.Fatalf("after %q offset = %d, want %d", s.key, m.Offset(), s.want)
		}
	}
	m.HandleKey("g")
	m.HandleKey("g")
	if m.Offset() != 0 {
		t.Errorf("gg: offset = %d, want 0", m.Offset())
	}
}

func TestCloseKeys(t *testing.T) {
	for _, k := range []string{"esc", "q"} {
		m := New()
		m.Open("f.txt", "hi", false, false)
		m.HandleKey(k)
		if m.IsVisible() {
			t.Errorf("%q did not close the modal", k)
		}
	}
}

func TestViewFitsTerminalAndShowsContent(t *testing.T) {
	m := New()
	m.Open("a-very-long-file-name-that-would-otherwise-wrap-the-title-row.md  (4 KB)",
		"# Heading\n"+strings.Repeat("word ", 200), true, true)
	const w, h = 60, 20
	out := m.ViewOverlay(w, h, strings.Repeat(strings.Repeat(".", w)+"\n", h))
	lines := strings.Split(out, "\n")
	if len(lines) > h {
		t.Errorf("rendered %d rows on a %d-row terminal", len(lines), h)
	}
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			t.Errorf("row %d is %d wide, terminal is %d", i, lipgloss.Width(l), w)
		}
	}
	if !strings.Contains(out, "Heading") || !strings.Contains(out, "esc close") {
		t.Error("missing content or footer")
	}
	m.HandleKey("G")
	if out := m.ViewOverlay(w, h, ""); !strings.Contains(out, "file truncated") {
		t.Error("truncated file has no trailer at the bottom")
	}
}

func TestHiddenViewReturnsBackground(t *testing.T) {
	m := New()
	if got := m.ViewOverlay(80, 24, "bg"); got != "bg" {
		t.Errorf("hidden modal changed the background: %q", got)
	}
}
