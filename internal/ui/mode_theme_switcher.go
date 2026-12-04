// internal/ui/mode_theme_switcher.go
//
// Theme-switcher mode key handler (Phase 5g).
//
// Forwards normalised keys to the theme-switcher overlay. On a
// result:
//   - Applies the theme immediately via App.applyTheme (theme.go), which
//     invalidates the render caches of messagepane / threadPanel /
//     sidebar and refreshes the components holding style snapshots
//     (compose / threadCompose, the confirm prompt).
//   - Forwards to themeSaveFn for persistence (per-workspace vs
//     global is encoded in result.Scope; a per-workspace save names
//     the workspace on screen).
//
// While the picker is open, the highlighted theme is applied live (not
// saved) as the selection moves, so the screen behind it previews it.
// Closing without choosing (Esc, or a click outside) restores the theme
// that was in use when the picker opened.
package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ui/styles"
)

// openThemeSwitcher opens the picker on the theme in use and records it
// so a cancelled preview can restore it.
func (a *App) openThemeSwitcher(scope core.ThemeScope, header string) {
	a.themePreviewFrom = styles.CurrentTheme()
	a.themeSwitcher.OpenWithScope(scope, header)
	a.themeSwitcher.SelectName(a.themePreviewFrom)
	a.SetMode(ModeThemeSwitcher)
}

// previewTheme applies name unless it is already the theme on screen.
func (a *App) previewTheme(name string) {
	if name != "" && !strings.EqualFold(name, styles.CurrentTheme()) {
		a.applyTheme(name)
	}
}

func handleThemeSwitcherMode(a *App, msg tea.KeyMsg) tea.Cmd {
	keyStr := msg.String()
	switch msg.Key().Code {
	case tea.KeyEnter:
		keyStr = "enter"
	case tea.KeyEscape:
		keyStr = "esc"
	case tea.KeyUp:
		keyStr = "up"
	case tea.KeyDown:
		keyStr = "down"
	case tea.KeyBackspace:
		keyStr = "backspace"
	}

	result := a.themeSwitcher.HandleKey(keyStr)
	if result != nil {
		a.themeSwitcher.Close()
		a.SetMode(ModeNormal)
		a.applyTheme(result.Name)
		// Save selection, after any save a cycle left pending, so
		// this one is the last write.
		a.SavePendingTheme()
		if a.settings != nil {
			a.settings.SaveTheme(a.activeTeamID, result.Name, result.Scope)
		}
		return nil
	}
	if !a.themeSwitcher.IsVisible() {
		// Closed without a choice: undo the preview.
		a.previewTheme(a.themePreviewFrom)
		a.SetMode(ModeNormal)
		return nil
	}
	a.previewTheme(a.themeSwitcher.Highlighted())
	return nil
}
