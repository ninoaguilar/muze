package webapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"muze/internal/library"
	"muze/internal/spotify"
)

var errPlaylistAccess = errors.New("Spotify denied playlist access; press c to grant playlist permissions")

func libraryError(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return ErrReconnect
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

func fetchPlaylists(ctx context.Context, endpoint, token, query string) ([]library.Playlist, error) {
	results := []library.Playlist{}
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
			if !spotify.ValidID(item.ID) {
				continue
			}
			owner := item.Owner.Name
			if owner == "" {
				owner = item.Owner.ID
			}
			if query == "" || strings.Contains(strings.ToLower(item.Name+" "+owner), query) {
				results = append(results, library.Playlist{URI: "spotify:playlist:" + item.ID, Name: item.Name, Owner: owner})
			}
		}
		if page.Next == nil || *page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}
	return results, nil
}

func fetchPlaylistTracks(ctx context.Context, endpoint, token string) ([]library.Track, error) {
	results := []library.Track{}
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
			if _, err := spotify.ParseTrackURI(item.URI); err == nil {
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

const spotifyPlaylistsURL = "https://api.spotify.com/v1/me/playlists"

func SearchPlaylists(ctx context.Context, query string) ([]library.Playlist, error) {
	token, err := spotifyAccessToken(ctx, true)
	if err != nil {
		return nil, err
	}
	items, err := fetchPlaylists(ctx, spotifyPlaylistsURL, token, query)
	if !errors.Is(err, errPlaylistAccess) {
		return items, err
	}
	// Existing installations need a new grant for private and collaborative playlists.
	if err := Connect(ctx); err != nil {
		return nil, err
	}
	token, err = spotifyAccessToken(ctx, false)
	if err != nil {
		return nil, err
	}
	return fetchPlaylists(ctx, spotifyPlaylistsURL, token, query)
}

func PlaylistTracks(ctx context.Context, uri string) ([]library.Track, error) {
	id, ok := strings.CutPrefix(uri, "spotify:playlist:")
	if !ok || !spotify.ValidID(id) {
		return nil, errors.New("invalid Spotify playlist")
	}
	token, err := spotifyAccessToken(ctx, false)
	if err != nil {
		return nil, err
	}
	tracks, err := fetchPlaylistTracks(ctx, "https://api.spotify.com/v1/playlists/"+id+"/items", token)
	if errors.Is(err, errPlaylistAccess) {
		return nil, errors.New("Spotify only exposes tracks for playlists you own or collaborate on")
	}
	return tracks, err
}
