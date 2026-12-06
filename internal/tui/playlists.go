package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"muze/internal/spotify/webapi"
)

type resultKind uint8

const (
	trackResults resultKind = iota
	playlistResults
	playlistTrackResults
)

type libraryMsg struct {
	id    int
	items []spotifyTrack
	kind  resultKind
	name  string
	err   error
}

func (m *model) listPlaylists() tea.Cmd {
	m.input.Blur()
	m.picker = pickerResults
	m.resultKind = playlistResults
	m.query, m.playlistQuery = "", ""
	m.results = nil
	m.selected = 0
	m.searching = true
	m.searchID++
	m.errorText = ""
	m.note = "Loading your playlists..."
	return searchLibrary("", m.searchID)
}

func searchLibrary(query string, id int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		items, err := webapi.SearchPlaylists(ctx, query)
		var rows []spotifyTrack
		for _, item := range items {
			rows = append(rows, spotifyTrack{URI: item.URI, Name: item.Name, Artist: item.Owner})
		}
		return libraryMsg{id: id, items: rows, kind: playlistResults, err: err}
	}
}

func openPlaylist(item spotifyTrack, id int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		tracks, err := webapi.PlaylistTracks(ctx, item.URI)
		return libraryMsg{id: id, items: tracks, kind: playlistTrackResults, name: item.Name, err: err}
	}
}
