package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestMyPlaylistsSearchIncludesLaterPages(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Query().Get("limit") != "50" {
			t.Error("incorrect playlist request")
		}
		switch r.URL.Query().Get("offset") {
		case "0":
			fmt.Fprintf(w, `{"items":[{"id":%q,"name":"Daytime","owner":{"display_name":"One"}}],"next":"https://untrusted.invalid/page"}`, testID)
		case "1":
			fmt.Fprintf(w, `{"items":[{"id":%q,"name":"Night Drive","owner":{"display_name":"My Account"}},null],"next":null}`, testID)
		default:
			t.Error("unexpected pagination offset")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	for _, query := range []string{"NIGHT", "my account", ""} {
		items, err := fetchMyPlaylists(context.Background(), server.URL, "token", query)
		expected := 1
		if query == "" {
			expected = 2
		}
		if err != nil || len(items) != expected {
			t.Fatalf("query %q = %v, %v", query, items, err)
		}
		if items[len(items)-1].Name != "Night Drive" || items[len(items)-1].URI != "spotify:playlist:"+testID {
			t.Errorf("incorrect playlist mapping: %+v", items)
		}
	}
	if requests != 6 {
		t.Errorf("expected two pages per query, got %d requests", requests)
	}
}

func TestPlaylistTracksHandlesCurrentAndLegacyItems(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "0" {
			fmt.Fprintf(w, `{"items":[{"item":{"type":"track","uri":%q,"name":"Current","artists":[{"name":"Artist"}]}},{"item":null},{"is_local":true,"item":{"type":"track","uri":%q}},{"item":{"type":"episode","uri":"spotify:episode:abc"}}],"next":"next"}`, testURI, testURI)
		} else {
			if r.URL.Query().Get("offset") != "4" {
				t.Error("offset must include skipped playlist entries")
			}
			fmt.Fprintf(w, `{"items":[{"track":{"type":"track","uri":%q,"name":"Legacy"}}],"next":null}`, testURI)
		}
	}))
	defer server.Close()
	tracks, err := fetchPlaylistTracks(context.Background(), server.URL, "token")
	if err != nil || len(tracks) != 2 || tracks[0].Name != "Current" || tracks[0].Artist != "Artist" || tracks[1].Name != "Legacy" {
		t.Fatalf("playlist tracks = %+v, %v", tracks, err)
	}
}

func TestPlaylistPermissionErrors(t *testing.T) {
	for _, code := range []int{401, 403, 429} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		_, err := fetchMyPlaylists(context.Background(), server.URL, "token", "")
		if err == nil || code == 401 && !errors.Is(err, errReconnect) || code == 403 && !errors.Is(err, errPlaylistAccess) {
			t.Errorf("HTTP %d = %v", code, err)
		}
		server.Close()
	}
}

func TestPlaylistNavigationAndTrackSelection(t *testing.T) {
	m := queuedModel(155, 28)
	updated, _ := m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	m = updated.(model)
	if m.picker != pickerPlaylists || !m.typing() || !strings.Contains(ansi.Strip(m.render()), "UP NEXT") {
		t.Fatal("playlist search should open beside the queue")
	}
	// An empty query lists the complete library.
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || !m.searching || m.resultKind != playlistResults {
		t.Fatal("blank playlist query should browse all playlists")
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
