package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const spotifyPlaylistsURL = "https://api.spotify.com/v1/me/playlists"

var errPlaylistAccess = errors.New("Spotify denied playlist access; press c to grant playlist permissions")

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

func libraryError(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return errReconnect
	case http.StatusForbidden:
		return errPlaylistAccess
	}
	return fmt.Errorf("Spotify playlists returned HTTP %d", code)
}

// Walk pages using our original endpoint, never forwarding credentials to a
// next-page host supplied by a response.
func playlistPageURL(endpoint string, offset int) string {
	return endpoint + "?" + url.Values{"limit": {"50"}, "offset": {fmt.Sprint(offset)}}.Encode()
}

func fetchMyPlaylists(ctx context.Context, endpoint, token, query string) ([]spotifyTrack, error) {
	results := []spotifyTrack{}
	query = strings.ToLower(strings.TrimSpace(query))
	for offset := 0; offset <= 100000; {
		var page struct {
			Items []struct {
				ID    string `json:"id"`
				Name  string `json:"name"`
				Owner struct {
					Name string `json:"display_name"`
					ID   string `json:"id"`
				} `json:"owner"`
			} `json:"items"`
			Next *string `json:"next"`
		}
		if err := getSpotifyJSON(ctx, playlistPageURL(endpoint, offset), token, "playlists", libraryError, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if !validTrackID(item.ID) {
				continue
			}
			owner := item.Owner.Name
			if owner == "" {
				owner = item.Owner.ID
			}
			if query == "" || strings.Contains(strings.ToLower(item.Name+" "+owner), query) {
				results = append(results, spotifyTrack{URI: "spotify:playlist:" + item.ID, Name: item.Name, Artist: owner})
			}
		}
		if page.Next == nil || *page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}
	return results, nil
}

func fetchPlaylistTracks(ctx context.Context, endpoint, token string) ([]spotifyTrack, error) {
	results := []spotifyTrack{}
	for offset := 0; offset <= 100000; {
		var page struct {
			Items []struct {
				Local bool      `json:"is_local"`
				Item  *apiTrack `json:"item"`
				Track *apiTrack `json:"track"`
			} `json:"items"`
			Next *string `json:"next"`
		}
		if err := getSpotifyJSON(ctx, playlistPageURL(endpoint, offset), token, "playlist tracks", libraryError, &page); err != nil {
			return nil, err
		}
		for _, entry := range page.Items {
			item := entry.Item
			if item == nil {
				item = entry.Track
			}
			if entry.Local || item == nil || item.Type != "track" {
				continue
			}
			if _, err := parseTrackURI(item.URI); err == nil {
				results = append(results, item.toTrack())
			}
		}
		if page.Next == nil || *page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}
	return results, nil
}

func searchLibrary(query string, id int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		token, err := spotifyAccessToken(ctx, true)
		var items []spotifyTrack
		if err == nil {
			items, err = fetchMyPlaylists(ctx, spotifyPlaylistsURL, token, query)
		}
		// Existing installations need one new grant for private/collaborative playlists.
		if errors.Is(err, errPlaylistAccess) {
			if err = connectSpotify(ctx); err == nil {
				if token, err = spotifyAccessToken(ctx, false); err == nil {
					items, err = fetchMyPlaylists(ctx, spotifyPlaylistsURL, token, query)
				}
			}
		}
		return libraryMsg{id: id, items: items, kind: playlistResults, err: err}
	}
}

func openPlaylist(item spotifyTrack, id int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		playlistID, ok := strings.CutPrefix(item.URI, "spotify:playlist:")
		if !ok || !validTrackID(playlistID) {
			return libraryMsg{id: id, err: errors.New("invalid Spotify playlist"), kind: playlistTrackResults}
		}
		token, err := spotifyAccessToken(ctx, false)
		var tracks []spotifyTrack
		if err == nil {
			tracks, err = fetchPlaylistTracks(ctx, "https://api.spotify.com/v1/playlists/"+playlistID+"/items", token)
		}
		if errors.Is(err, errPlaylistAccess) {
			err = errors.New("Spotify only exposes tracks for playlists you own or collaborate on")
		}
		return libraryMsg{id: id, items: tracks, kind: playlistTrackResults, name: item.Name, err: err}
	}
}
