package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	spotifySearchURL = "https://api.spotify.com/v1/search"
	spotifyQueueURL  = "https://api.spotify.com/v1/me/player/queue"
)

type spotifyTrack struct{ URI, Name, Artist, Album string }

func searchSpotify(ctx context.Context, query string) ([]spotifyTrack, error) {
	token, err := spotifyAccessToken(ctx, true)
	if err != nil {
		return nil, err
	}
	return fetchSpotifyTracks(ctx, spotifySearchURL, token, query)
}
func readSpotifyQueue(ctx context.Context) ([]spotifyTrack, error) {
	token, err := spotifyAccessToken(ctx, false)
	if err != nil {
		return nil, err
	}
	return fetchSpotifyQueue(ctx, spotifyQueueURL, token)
}

var spotifyHTTP = &http.Client{Timeout: 15 * time.Second}
var errNoContent = errors.New("no content")

type apiTrack struct {
	Type    string `json:"type"`
	URI     string `json:"uri"`
	Name    string `json:"name"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Name string `json:"name"`
	} `json:"album"`
}

func (item apiTrack) toTrack() spotifyTrack {
	artists := make([]string, 0, len(item.Artists))
	for _, artist := range item.Artists {
		artists = append(artists, artist.Name)
	}
	return spotifyTrack{URI: item.URI, Name: item.Name, Artist: strings.Join(artists, ", "), Album: item.Album.Name}
}
func getSpotifyJSON(ctx context.Context, endpoint, accessToken, label string, statusError func(int) error, dst any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := spotifyHTTP.Do(request)
	if err != nil {
		return fmt.Errorf("Spotify %s failed: %w", label, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return statusError(response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(dst); err != nil {
		return fmt.Errorf("unreadable Spotify %s response: %w", label, err)
	}
	return nil
}
func fetchSpotifyQueue(ctx context.Context, endpoint, accessToken string) ([]spotifyTrack, error) {
	var payload struct {
		Queue []apiTrack `json:"queue"`
	}
	err := getSpotifyJSON(ctx, endpoint, accessToken, "queue", func(code int) error {
		switch code {
		case http.StatusNoContent:
			return errNoContent
		case http.StatusUnauthorized, http.StatusForbidden:
			return errReconnect
		}
		return fmt.Errorf("Spotify queue returned HTTP %d", code)
	}, &payload)
	if errors.Is(err, errNoContent) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tracks := make([]spotifyTrack, 0, len(payload.Queue))
	for _, item := range payload.Queue {
		if item.Type == "track" {
			tracks = append(tracks, item.toTrack())
		}
	}
	return tracks, nil
}
func fetchSpotifyTracks(ctx context.Context, endpoint, accessToken, query string) ([]spotifyTrack, error) {
	params := url.Values{"q": {query}, "type": {"track"}, "limit": {"20"}}
	var payload struct {
		Tracks struct {
			Items []apiTrack `json:"items"`
		} `json:"tracks"`
	}
	err := getSpotifyJSON(ctx, endpoint+"?"+params.Encode(), accessToken, "search", func(code int) error {
		switch code {
		case http.StatusUnauthorized:
			return errReconnect
		case http.StatusForbidden:
			return errors.New("Spotify denied search; check your app's development mode access")
		}
		return fmt.Errorf("Spotify search returned HTTP %d", code)
	}, &payload)
	if err != nil {
		return nil, err
	}
	tracks := make([]spotifyTrack, 0, len(payload.Tracks.Items))
	for _, item := range payload.Tracks.Items {
		if _, err := parseTrackURI(item.URI); err == nil {
			tracks = append(tracks, item.toTrack())
		}
	}
	return tracks, nil
}
