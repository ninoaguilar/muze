package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestEqualizerSettlesAndReducedMotionIsStatic(t *testing.T) {
	m := playingModel()
	m.ui.prefs = preferences{Effect: "equalizer"}
	for range 100 {
		m.animate()
	}
	sum := 0.0
	for _, bar := range m.ui.bars {
		sum += bar
	}
	if sum < 1 {
		t.Fatal("playing indicator did not animate")
	}
	m.status.State = "paused"
	for range 250 {
		m.animate()
	}
	for _, bar := range m.ui.bars {
		if math.Abs(bar) > 0.01 {
			t.Fatal("paused equalizer did not settle")
		}
	}
	m.status.State = "playing"
	m.ui.prefs.ReducedMotion = true
	before := m.ui.spinner.View()
	for range 25 {
		m.animate()
	}
	if m.ui.spinner.View() != before {
		t.Fatal("reduced motion animated the spinner")
	}
	if strings.ContainsAny(ansi.Strip(m.playingIndicator()), "▁▂▃▄▅▆▇█") {
		t.Fatal("reduced motion should use a static indicator")
	}
}

func TestVisualProgressDoesNotMutateSpotifyState(t *testing.T) {
	m := playingModel()
	m.ui.prefs.ReducedMotion = false
	m.ui.observedAt = time.Now().Add(-1500 * time.Millisecond)
	display := m.displayStatus()
	if display.PositionSeconds <= m.status.PositionSeconds || display.PositionSeconds > m.status.PositionSeconds+2 {
		t.Fatal("visual progress should interpolate at most two seconds")
	}
	if m.status.PositionSeconds != 15 {
		t.Fatal("visual interpolation changed observed Spotify status")
	}
	m.status.State = "paused"
	if m.displayStatus().PositionSeconds != m.status.PositionSeconds {
		t.Fatal("paused timeline advanced")
	}
}

func TestSettingsPersistWithoutChangingCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := saveClientID("0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	dir, _ := muzeConfigDir()
	before, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	want := preferences{Effect: "pulse", ReducedMotion: true}
	if err := savePreferences(want); err != nil {
		t.Fatal(err)
	}
	if got := loadPreferences(); got != want {
		t.Fatalf("preferences=%+v; want %+v", got, want)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if string(before) != string(after) {
		t.Fatal("saving appearance changed client ID")
	}
}

func TestHelpAndSettingsPreservePlayer(t *testing.T) {
	m := playingModel()
	before := m.status
	updated, _ := m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	m = updated.(model)
	if !m.ui.showHelp || !strings.Contains(ansi.Strip(m.render()), "MUZE / HELP") {
		t.Fatal("help did not open")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(model)
	if m.ui.showHelp || m.status != before {
		t.Fatal("closing help changed playback")
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: ',', Text: ","})
	m = updated.(model)
	if m.ui.form == nil || m.ui.formKind != "settings" || cmd == nil {
		t.Fatal("settings did not open Huh form")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(model)
	if m.ui.form != nil || m.status != before {
		t.Fatal("cancel settings changed playback")
	}
}

func TestHuhSettingsSubmissionSavesAndApplies(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := playingModel()
	m.openSettings()
	m.ui.draft.Preferences = preferences{Effect: "off", ReducedMotion: true}
	m.ui.form.State = huh.StateCompleted
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || m.ui.form != nil {
		t.Fatal("settings submission did not save")
	}
	updated, _ = m.Update(cmd())
	m = updated.(model)
	if m.ui.prefs.Effect != "off" || !m.ui.prefs.ReducedMotion || loadPreferences() != m.ui.prefs {
		t.Fatal("settings were not saved and applied")
	}
}

func TestPlaylistFuzzyFilterOwnsKeysAndSelectsCorrectItem(t *testing.T) {
	m := playingModel()
	m.picker = pickerResults
	m.resultKind = playlistResults
	m.results = []spotifyTrack{{URI: "spotify:playlist:" + testID, Name: "Morning"}, {URI: "spotify:playlist:" + testID, Name: "Night Drive"}}
	m.playlistItems = m.results
	m.ui.playlists = newPlaylistList(m.results)
	m.resizePlaylistList()
	updated, _ := m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	m = updated.(model)
	if !m.ui.playlists.SettingFilter() {
		t.Fatal("/ did not start fuzzy filtering")
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	m = updated.(model)
	if m.picker != pickerResults || m.ui.playlists.FilterValue() != "s" {
		t.Fatal("filter input dispatched the song search shortcut")
	}
	_ = cmd
	m.ui.playlists.SetFilterText("ngt")
	m.ui.playlists.SetFilterState(list.FilterApplied)
	// SetFilterText uses Bubbles' fuzzy matcher, including non-contiguous letters.
	if item, ok := m.ui.playlists.SelectedItem().(playlistItem); !ok || item.track.Name != "Night Drive" {
		t.Fatal("fuzzy match did not select Night Drive")
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || m.playlistName != "Night Drive" {
		t.Fatal("enter did not open the filtered playlist")
	}
}

func TestNewScreensFitTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {40, 12}, {60, 26}, {80, 24}, {155, 28}} {
		for _, mode := range []string{"help", "settings", "clientID"} {
			m := playingModel()
			m.width, m.height = size[0], size[1]
			switch mode {
			case "help":
				m.ui.showHelp = true
			case "settings":
				m.openSettings()
			case "clientID":
				m.authScreen = true
				m.clientIDForm()
			}
			lines := strings.Split(m.render(), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v %s overflowed height", size, mode)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > size[0] {
					t.Errorf("%v %s overflowed width", size, mode)
				}
			}
		}
	}
}
