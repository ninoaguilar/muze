package webapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testID = "4uLU6hMCjMI75M1A2tKUQC"
const testURI = "spotify:track:" + testID

func TestSpotifySearchMapsTracks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "10" {
			t.Error("Spotify search supports at most 10 results per request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" || r.URL.Query().Get("q") != "night drive" || r.URL.Query().Get("type") != "track" {
			t.Error("incorrect search request")
		}
		fmt.Fprintf(w, `{"tracks":{"items":[{"uri":%q,"name":"Night Drive","artists":[{"name":"Artist One"},{"name":"Artist Two"}],"album":{"name":"Album"}},{"uri":"invalid"}]}}`, testURI)
	}))
	defer server.Close()
	tracks, err := fetchTracks(context.Background(), server.URL, "test-token", "night drive")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("tracks = %v, %v", tracks, err)
	}
	if tracks[0].Artist != "Artist One, Artist Two" || tracks[0].Album != "Album" || tracks[0].URI != testURI {
		t.Errorf("mapped track = %+v", tracks[0])
	}
}

func TestSpotifyQueueMapsUpcomingSongs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer queue-token" {
			t.Error("wrong authorization")
		}
		fmt.Fprintf(w, `{"queue":[{"type":"track","uri":%q,"name":"Next Song","artists":[{"name":"Next Artist"}]},{"type":"episode","name":"Podcast"}]}`, testURI)
	}))
	defer server.Close()
	tracks, err := fetchQueue(context.Background(), server.URL, "queue-token")
	if err != nil || len(tracks) != 1 || tracks[0].Name != "Next Song" || tracks[0].Artist != "Next Artist" {
		t.Fatalf("queue = %v, %v", tracks, err)
	}
}

func TestAPIStatusHandling(t *testing.T) {
	for _, code := range []int{401, 403, 204, 429} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
			defer server.Close()
			_, err := fetchQueue(context.Background(), server.URL, "token")
			if code == 204 {
				if err != nil {
					t.Error(err)
				}
			} else if code == 401 || code == 403 {
				if !errors.Is(err, ErrReconnect) {
					t.Errorf("queue error = %v", err)
				}
			} else if err == nil {
				t.Fatal("rate limit ignored")
			}
			_, err = fetchTracks(context.Background(), server.URL, "token", "q")
			if code == 401 && !errors.Is(err, ErrReconnect) {
				t.Errorf("search error = %v", err)
			}
			if err == nil {
				t.Fatal("search status ignored")
			}
		})
	}
}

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
		items, err := fetchPlaylists(context.Background(), server.URL, "token", query)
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
		_, err := fetchPlaylists(context.Background(), server.URL, "token", "")
		if err == nil || code == 401 && !errors.Is(err, ErrReconnect) || code == 403 && !errors.Is(err, errPlaylistAccess) {
			t.Errorf("HTTP %d = %v", code, err)
		}
		server.Close()
	}
}
