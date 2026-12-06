package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPlaylistNavigationAndTrackSelection(t *testing.T) {
	m := queuedModel(155, 28)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	m = updated.(model)
	if m.picker != pickerResults || m.typing() || !strings.Contains(ansi.Strip(m.render()), "UP NEXT") {
		t.Fatal("playlist list should open beside the queue without text entry")
	}
	if cmd == nil || !m.searching || m.resultKind != playlistResults {
		t.Fatal("P should immediately load the complete library")
	}
	item := spotifyTrack{URI: "spotify:playlist:" + testID, Name: "My Playlist", Artist: "Me"}
	updated, _ = m.Update(libraryMsg{id: m.searchID, kind: playlistResults, items: []spotifyTrack{item}})
	m = updated.(model)
	if !strings.Contains(ansi.Strip(m.render()), "My Playlist") {
		t.Fatal("playlist results not visible")
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || !m.searching || m.resultKind != playlistTrackResults {
		t.Fatal("enter should open playlist without playing its URI as a track")
	}
	updated, _ = m.Update(libraryMsg{id: m.searchID, kind: playlistTrackResults, name: item.Name, items: []spotifyTrack{{URI: testURI, Name: "Chosen"}}})
	m = updated.(model)
	if !strings.Contains(ansi.Strip(m.render()), "Chosen") {
		t.Fatal("playlist tracks not visible")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = updated.(model)
	if m.resultKind != playlistResults || len(m.results) != 1 || m.results[0].Name != item.Name {
		t.Fatal("backspace should restore playlist results")
	}
	// Re-open and play a track through the existing player interface.
	m.resultKind = playlistTrackResults
	m.results = []spotifyTrack{{URI: testURI, Name: "Chosen"}}
	fake := &fakePlayer{after: spotifyStatus{State: "playing", Title: "Chosen", URL: testURI}, changed: true}
	m.player = fake
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	updated, _ = m.Update(cmd())
	m = updated.(model)
	if len(fake.played) != 1 || fake.played[0] != testURI || m.picker != pickerClosed {
		t.Fatal("playlist track did not play")
	}
}

func TestStalePlaylistResponseAndSearchToggle(t *testing.T) {
	m := playingModel()
	m.picker = pickerResults
	m.searchID = 3
	m.searching = true
	updated, _ := m.Update(libraryMsg{id: 2, kind: playlistResults, items: []spotifyTrack{{Name: "Old"}}})
	m = updated.(model)
	if !m.searching || len(m.results) != 0 {
		t.Fatal("stale playlist response was accepted")
	}
	m.openPicker(pickerSearch)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(model)
	if m.picker != pickerPlaylists {
		t.Fatal("tab should switch to playlists")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(model)
	if m.picker != pickerSearch {
		t.Fatal("tab should switch back to songs")
	}
}

func TestPlaylistLayoutsFitTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 12}, {80, 24}, {155, 20}, {200, 50}} {
		for _, kind := range []resultKind{playlistResults, playlistTrackResults} {
			m := queuedModel(size[0], size[1])
			m.picker = pickerResults
			m.resultKind = kind
			m.playlistName = strings.Repeat("Long playlist ", 10)
			m.results = []spotifyTrack{{Name: strings.Repeat("Long name ", 10), Artist: "Owner"}}
			lines := strings.Split(m.render(), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v playlist overflowed height", size)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > size[0] {
					t.Errorf("%v playlist overflowed width", size)
				}
			}
		}
	}
}
