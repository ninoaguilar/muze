package tui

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

	"muze/internal/spotify/webapi"
)

func TestEqualizerSettlesAndReducedMotionIsStatic(t *testing.T) {
	m := playingModel()
	m.width, m.height = 155, 28
	m.ui.prefs = preferences{Effect: "equalizer"}
	m.ui.audio = &audioSpectrum{started: true}
	for i := range m.ui.audio.values {
		m.ui.audio.values[i] = 0.6
	}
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
	lines := make([]string, 24)
	m.drawPlayingEffect(lines, 100)
	if strings.Join(lines, "") != "" {
		t.Fatal("reduced motion should hide the playing effect")
	}
}

func TestPlaybackAnimationUsesSparePlayerSpace(t *testing.T) {
	for _, size := range []struct {
		width, height int
		visible       bool
	}{{40, 12, false}, {80, 24, false}, {155, 20, false}, {155, 28, true}, {200, 50, true}} {
		m := queuedModel(size.width, size.height)
		m.ui.prefs = preferences{Effect: "off"}
		base := strings.Split(ansi.Strip(m.render()), "\n")
		m.ui.prefs.Effect = "equalizer"
		for i := range m.ui.bars {
			m.ui.bars[i] = 0.5
		}
		animated := strings.Split(ansi.Strip(m.render()), "\n")
		changed := 0
		for i, line := range animated {
			if line != base[i] {
				changed++
				if i < 12 || i >= len(animated)-6 {
					t.Errorf("%dx%d animation changed row %d outside the player center", size.width, size.height, i)
				}
			}
		}
		if size.visible && changed < 3 || !size.visible && changed != 0 {
			t.Errorf("%dx%d animation changed %d rows, visible should be %t", size.width, size.height, changed, size.visible)
		}
	}
}

func TestSpectrumFitsEntireWidth(t *testing.T) {
	m := playingModel()
	m.ui.prefs = preferences{Effect: "equalizer"}
	for i := range m.ui.bars {
		m.ui.bars[i] = 1
	}
	for _, width := range []int{64, 80, 100, 155, 196} {
		lines := make([]string, 24)
		m.drawPlayingEffect(lines, width)
		for _, line := range lines {
			plain := ansi.Strip(line)
			if strings.Contains(plain, "…") || ansi.StringWidth(line) > width {
				t.Fatalf("spectrum overflows at width %d: %q", width, plain)
			}
		}
	}
}

func TestAccentedTrackUsesLargeTitle(t *testing.T) {
	if title, _ := displayHeadline("Sueña", 80); title == nil {
		t.Fatal("accented title fell back to the small card")
	}
}

func TestNowPlayingMetadataIsVerticallyCentered(t *testing.T) {
	m := queuedModel(83, 24)
	m.ui.prefs.Effect = "off"
	m.status.Title = "Johnny Dang (with Paul Wall & DRODi)"
	for _, height := range []int{7, 13, 24} {
		lines := m.heroInfo(79, height)
		first, last := height, -1
		for i, line := range lines {
			if strings.TrimSpace(ansi.Strip(line)) != "" {
				first = min(first, i)
				last = i
				bgEnd := strings.IndexByte(line, 'm')
				if bgEnd < 0 {
					t.Fatalf("height %d row %d has no ANSI background", height, i)
				}
				background := line[:bgEnd+1]
				if !strings.Contains(line, ansi.ResetStyle+background+" ") {
					t.Errorf("height %d row %d lost its background after the text", height, i)
				}
			}
		}
		if bottom := height - 1 - last; last < 0 || bottom < first || bottom > first+1 {
			t.Errorf("height %d: metadata rows %d–%d are off-center", height, first, last)
		}
		if first >= 2 && lines[0] == lines[1] {
			t.Errorf("height %d: expected the background to vary by row", height)
		}
	}
}

func TestSingleColumnPlayerStaysCompactWhenResized(t *testing.T) {
	for _, height := range []int{18, 24, 32, 45} {
		m := queuedModel(90, height)
		m.ui.prefs.Effect = "off"
		lines := m.hero(86, height-10)
		if len(lines) < 5 {
			t.Fatalf("height %d: too few player rows", height)
		}
		plain := ansi.Strip(strings.Join(lines, "\n"))
		for _, want := range []string{"NOW PLAYING", m.status.Artist, m.status.Album} {
			if !strings.Contains(plain, want) {
				t.Errorf("height %d should contain %q", height, want)
			}
		}
		last := ansi.Strip(lines[len(lines)-1])
		if !strings.Contains(last, "UP NEXT") || !strings.Contains(last, "Upcoming Song") {
			t.Errorf("height %d lost queue preview: %q", height, last)
		}
		if strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "SPOTIFY QUEUE") {
			t.Errorf("height %d expanded the queue", height)
		}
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
	if err := webapi.SaveClientID("0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	dir, _ := webapi.ConfigDir()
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

func TestCompactViewsExposeFocusedContent(t *testing.T) {
	for _, size := range [][2]int{{28, 8}, {40, 12}} {
		m := queuedModel(size[0], size[1])
		assertVisible := func(want ...string) {
			t.Helper()
			plain := ansi.Strip(m.render())
			for _, label := range want {
				if !strings.Contains(plain, label) {
					t.Errorf("%v missing %q in:\n%s", size, label, plain)
				}
			}
		}
		m.openPicker(pickerSearch)
		m.input.SetValue("night drive")
		assertVisible("night drive", "ENTER SEARCH")
		m.picker = pickerResults
		m.results = []spotifyTrack{{Name: "First Song"}, {Name: "Selected Song"}}
		m.selected = 1
		assertVisible("› Selected Song", "ENTER PLAY")
		m.resultKind = playlistResults
		m.ui.playlists = newPlaylistList([]spotifyTrack{{Name: "Selected Playlist"}})
		m.resizePlaylistList()
		assertVisible("Selected Playlist", "ENTER OPEN")
		m.openSettings()
		assertVisible("Equalizer", "Esc back")
		m.clientIDForm()
		m.ui.form.GetFocusedField().Focus()
		updated, _ := m.Update(tea.PasteMsg{Content: "0123456789abcdef"})
		m = updated.(model)
		assertVisible("0123456789abcdef", "Enter sign in")
		m.ui.form = nil
		m.authScreen = true
		m.authChecking = false
		m.errorText = "Spotify sign-in timed out"
		assertVisible("Spotify sign-in timed out", "Enter retry")
	}
}

func TestEscapeMovesBackWithoutQuitting(t *testing.T) {
	m := playingModel()
	escape := tea.KeyPressMsg{Code: tea.KeyEscape}
	m.picker, m.resultKind = pickerResults, playlistTrackResults
	m.playlistItems = []spotifyTrack{{Name: "My Playlist"}}
	updated, cmd := m.Update(escape)
	m = updated.(model)
	if cmd != nil || m.resultKind != playlistResults || len(m.results) != 1 {
		t.Fatal("Escape should restore the playlist list")
	}
	updated, _ = m.Update(escape)
	m = updated.(model)
	updated, cmd = m.Update(escape)
	if cmd != nil || updated.(model).picker != pickerClosed {
		t.Fatal("Escape on the player should leave it open")
	}
}
