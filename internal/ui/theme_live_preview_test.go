package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gammons/slk/internal/config"
	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ui/styles"
	"github.com/gammons/slk/internal/ui/themeswitcher"
)

// livePreviewApp opens the picker (Dracula, Light, Dark) on the dark
// palette with a recording saver. styles.Apply is process-global, so
// the palette is reset to dark when the test ends (see the containment
// note on TestThemeSwitcherModeKeys).
func livePreviewApp(t *testing.T) (*App, *[]themeSave) {
	t.Helper()
	styles.Apply("dark", config.Theme{})
	t.Cleanup(func() { styles.Apply("dark", config.Theme{}) })
	a := NewApp()
	var saves []themeSave
	a.setThemeSaverForTest(func(teamID, name string, sc core.ThemeScope) {
		saves = append(saves, themeSave{teamID: teamID, name: name, scope: sc})
	})
	a.SetThemeItems(themeSwitcherItems())
	a.openThemeSwitcher(themeswitcher.ScopeGlobal, "")
	return a, &saves
}

func TestThemeSwitcher_MovingPreviewsWithoutSaving(t *testing.T) {
	a, saves := livePreviewApp(t)
	dark := styles.Primary

	_ = dispatchModeKey(a, keyPress('k')) // opens on Dark (the theme in use); k -> Light
	if want := lipgloss.Color(lightPrimary); !colorEqual(styles.Primary, want) {
		t.Fatalf("styles.Primary = %v, want Light's %v", styles.Primary, want)
	}
	if len(*saves) != 0 {
		t.Errorf("previewing saved %d times, want 0", len(*saves))
	}

	_ = dispatchModeKey(a, keyCode(tea.KeyEscape))
	if !colorEqual(styles.Primary, dark) {
		t.Errorf("esc left styles.Primary = %v, want the original dark palette back", styles.Primary)
	}
	if a.mode != ModeNormal || len(*saves) != 0 {
		t.Errorf("mode = %v saves = %d after esc", a.mode, len(*saves))
	}
}

func TestThemeSwitcher_EnterKeepsAndSavesThePreview(t *testing.T) {
	a, saves := livePreviewApp(t)
	_ = dispatchModeKey(a, keyPress('k'))
	_ = dispatchModeKey(a, keyCode(tea.KeyEnter))
	if len(*saves) != 1 || (*saves)[0].name != "Light" {
		t.Fatalf("saves = %+v, want one save of Light", *saves)
	}
	if want := lipgloss.Color(lightPrimary); !colorEqual(styles.Primary, want) {
		t.Errorf("styles.Primary = %v, want Light kept", styles.Primary)
	}
}

func TestThemeSwitcher_OpensOnTheThemeInUse(t *testing.T) {
	styles.Apply("Light", config.Theme{})
	t.Cleanup(func() { styles.Apply("dark", config.Theme{}) })
	a := NewApp()
	a.SetThemeItems(themeSwitcherItems())
	a.openThemeSwitcher(themeswitcher.ScopeGlobal, "")
	if got := a.themeSwitcher.Highlighted(); got != "Light" {
		t.Errorf("picker opened on %q, want the theme in use (Light)", got)
	}
}

// A query that matches nothing leaves the last preview on screen
// rather than snapping back.
func TestThemeSwitcher_NoMatchKeepsPreview(t *testing.T) {
	a, _ := livePreviewApp(t)
	_ = dispatchModeKey(a, keyPress('k'))
	for _, r := range "zzz" {
		_ = dispatchModeKey(a, keyPress(r))
	}
	if want := lipgloss.Color(lightPrimary); !colorEqual(styles.Primary, want) {
		t.Errorf("styles.Primary = %v, want the Light preview kept", styles.Primary)
	}
}
