package main

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testID = "4uLU6hMCjMI75M1A2tKUQC"
const testURI = "spotify:track:" + testID

func TestParseTrackURI(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{testURI, testURI}, {"https://open.spotify.com/track/" + testID + "?si=shared", testURI}, {"https://open.spotify.com/intl-en/track/" + testID, testURI},
		{"https://open.spotify.com/playlist/" + testID, ""}, {"https://evil.example/track/" + testID, ""}, {testURI + `" & say "bad`, ""}, {"spotify:track:short", ""},
	} {
		got, err := parseTrackURI(tc.input)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("parseTrackURI(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}
func playingModel() model {
	m := newModel(&fakePlayer{})
	m.authScreen, m.authChecking = false, false
	m.loaded = true
	m.status = spotifyStatus{State: "playing", Title: "Amazing", Artist: "Kanye West", Album: "808s & Heartbreak", URL: testURI, DurationMS: 238000, PositionSeconds: 15, Volume: 42}
	return m
}
func queuedModel(width, height int) model {
	m := playingModel()
	m.width, m.height = width, height
	m.queue.tracks = []spotifyTrack{{Name: "Upcoming Song", Artist: "Next Artist"}}
	return m
}
func TestResponsiveLayoutFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {20, 6}, {28, 8}, {40, 12}, {54, 18}, {80, 24}, {104, 18}, {110, 24}, {140, 36}, {155, 20}, {155, 28}, {200, 50}, {250, 60}} {
		for _, mode := range []pickerMode{pickerClosed, pickerSearch, pickerLink, pickerResults} {
			m := queuedModel(size[0], size[1])
			m.status.Title = "A Long Song Title That Should Be Truncated On Narrow Screens"
			m.picker = mode
			m.input.SetWidth(m.inputWidth())
			m.query = "a long search query"
			m.results = []spotifyTrack{{Name: "First Song", Artist: "First Artist"}, {Name: "Selected Song", Artist: "Selected Artist"}}
			m.selected = 1
			lines := strings.Split(m.render(), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v mode %d rendered %d rows", size, mode, len(lines))
			}
			for row, line := range lines {
				if w := ansi.StringWidth(line); w > size[0] {
					t.Errorf("%v mode %d row %d rendered %d columns", size, mode, row, w)
				}
			}
		}
	}
}
func TestPlayerUsesWideTerminalAndKeepsCompactControls(t *testing.T) {
	m := queuedModel(155, 28)
	plain := ansi.Strip(m.render())
	if w := ansi.StringWidth(strings.TrimSpace(strings.Split(plain, "\n")[1])); w < 150 {
		t.Errorf("only used %d columns", w)
	}
	if !strings.Contains(plain, "UP NEXT") || strings.Count(plain, "█") < 20 {
		t.Fatal("wide player lost queue or display title")
	}
	m.width, m.height = 40, 12
	plain = ansi.Strip(m.render())
	if !strings.Contains(plain, "s search") || !strings.Contains(plain, "u URL") {
		t.Fatal("compact player hides music selection controls")
	}
}
func TestShortWidePlayerUsesMusicLayout(t *testing.T) {
	m := queuedModel(155, 20)
	m.status.Title = "Murdergram Deux (feat. Eminem)"
	view := ansi.Strip(m.render())
	if !strings.Contains(view, "UP NEXT") || strings.Count(view, "█") < 20 || !strings.Contains(view, "(feat. Eminem)") {
		t.Fatal("short wide layout lost queue, headline, or remaining title")
	}
}
func TestUpNextSurvivesSearchAtEverySize(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {155, 16}, {155, 17}, {155, 18}, {155, 19}, {155, 20}} {
		m := queuedModel(size[0], size[1])
		home := ansi.Strip(m.render())
		if !strings.Contains(home, "UP NEXT") || !strings.Contains(home, "Upcoming Song") {
			t.Errorf("%v home hides queue", size)
		}
		updated, _ := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
		m = updated.(model)
		view := ansi.Strip(m.render())
		if !strings.Contains(view, "FIND MUSIC") || !strings.Contains(view, "UP NEXT") || !strings.Contains(view, "Upcoming Song") {
			t.Errorf("%v search hides queue", size)
		}
		if size[0] == 155 && size[1] >= 18 && m.input.Width() > mainPaneWidth(151)-10 {
			t.Errorf("%v input overflows main pane", size)
		}
		m.picker = pickerResults
		m.results = []spotifyTrack{{Name: "Selected Song", Artist: "Selected Artist"}}
		view = ansi.Strip(m.render())
		if !strings.Contains(view, "Selected Song") || !strings.Contains(view, "UP NEXT") {
			t.Errorf("%v results hide selection or queue", size)
		}
		updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		m = updated.(model)
		view = ansi.Strip(m.render())
		if !strings.Contains(view, "UP NEXT") || strings.Contains(view, "FIND MUSIC") {
			t.Errorf("%v escape did not restore player", size)
		}
	}
}
func TestSpotifyTokenIsStoredPrivately(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := saveToken(&oauth2.Token{AccessToken: "test", RefreshToken: "refresh"}); err != nil {
		t.Fatal(err)
	}
	path, _ := tokenPath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("token permissions = %o", info.Mode().Perm())
	}
	dir, _ := muzeConfigDir()
	info, err = os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("config directory is not private")
	}
	loaded, err := loadToken()
	if err != nil || loaded.RefreshToken != "refresh" {
		t.Fatalf("token roundtrip: %v, %v", loaded, err)
	}
}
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
	tracks, err := fetchSpotifyTracks(context.Background(), server.URL, "test-token", "night drive")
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
	tracks, err := fetchSpotifyQueue(context.Background(), server.URL, "queue-token")
	if err != nil || len(tracks) != 1 || tracks[0].Name != "Next Song" || tracks[0].Artist != "Next Artist" {
		t.Fatalf("queue = %v, %v", tracks, err)
	}
}
func TestAPIStatusHandling(t *testing.T) {
	for _, code := range []int{401, 403, 204, 429} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
			defer server.Close()
			_, err := fetchSpotifyQueue(context.Background(), server.URL, "token")
			if code == 204 {
				if err != nil {
					t.Error(err)
				}
			} else if code == 401 || code == 403 {
				if !errors.Is(err, errReconnect) {
					t.Errorf("queue error = %v", err)
				}
			} else if err == nil {
				t.Fatal("rate limit ignored")
			}
			_, err = fetchSpotifyTracks(context.Background(), server.URL, "token", "q")
			if code == 401 && !errors.Is(err, errReconnect) {
				t.Errorf("search error = %v", err)
			}
			if err == nil {
				t.Fatal("search status ignored")
			}
		})
	}
}
func TestTickSkipsPollWhileOneIsInFlight(t *testing.T) {
	m := playingModel()
	m.polling = true
	updated, _ := m.Update(tickMsg{})
	if !updated.(model).polling {
		t.Fatal("tick cleared poll flag")
	}
	m.polling = false
	updated, _ = m.Update(tickMsg{})
	if !updated.(model).polling {
		t.Fatal("tick did not start poll")
	}
}

type fakePlayer struct {
	status, after spotifyStatus
	changed       bool
	err           error
	acted         []action
	played        []string
}

func (f *fakePlayer) Status() (spotifyStatus, error) { return f.status, f.err }
func (f *fakePlayer) Perform(kind action, _ spotifyStatus) (spotifyStatus, bool, error) {
	f.acted = append(f.acted, kind)
	return f.after, f.changed, f.err
}
func (f *fakePlayer) Play(uri string, _ spotifyStatus) (spotifyStatus, bool, error) {
	f.played = append(f.played, uri)
	return f.after, f.changed, f.err
}
func TestSpaceTogglesThroughThePlayer(t *testing.T) {
	fake := &fakePlayer{after: spotifyStatus{State: "paused", URL: testURI}, changed: true}
	m := playingModel()
	m.player = fake
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = updated.(model)
	if !m.busy || cmd == nil {
		t.Fatal("space did not start command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(model)
	if len(fake.acted) != 1 || fake.acted[0] != playPause || m.busy || m.note != "Confirmed: Spotify is paused" {
		t.Fatalf("action=%v busy=%v note=%q", fake.acted, m.busy, m.note)
	}
}
func TestPlayerErrorSurfacesInTheModel(t *testing.T) {
	fake := &fakePlayer{err: errors.New("Spotify did not respond within 10 seconds")}
	m := playingModel()
	m.player = fake
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(model)
	updated, _ = m.Update(cmd())
	m = updated.(model)
	if m.errorText != fake.err.Error() || m.note != "Spotify command failed" {
		t.Fatalf("error=%q note=%q", m.errorText, m.note)
	}
}
func TestSelectedResultPlaysThroughThePlayer(t *testing.T) {
	fake := &fakePlayer{after: spotifyStatus{State: "playing", Title: "Chosen", URL: testURI}, changed: true}
	m := playingModel()
	m.player = fake
	m.picker = pickerResults
	m.results = []spotifyTrack{{URI: testURI, Name: "Chosen"}}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	updated, _ = m.Update(cmd())
	m = updated.(model)
	if len(fake.played) != 1 || fake.played[0] != testURI || m.note != "Confirmed: Spotify is playing Chosen" || m.picker != pickerClosed {
		t.Fatalf("played=%v note=%q picker=%v", fake.played, m.note, m.picker)
	}
}
func TestStaleAsyncResponsesAreIgnored(t *testing.T) {
	m := playingModel()
	m.generation = 3
	m.polling = true
	updated, _ := m.Update(statusMsg{generation: 2, status: spotifyStatus{Title: "Old"}})
	if updated.(model).status.Title != m.status.Title {
		t.Fatal("stale poll overwrote status")
	}
	if !updated.(model).polling {
		t.Fatal("stale poll cleared the newer poll")
	}
	m.picker = pickerResults
	m.searchID = 2
	m.searching = true
	updated, _ = m.Update(searchMsg{id: 1, tracks: []spotifyTrack{{Name: "Old"}}})
	if !updated.(model).searching || len(updated.(model).results) != 0 {
		t.Fatal("stale search accepted")
	}
	m.queue.uri = "new"
	updated, _ = m.Update(queueMsg{uri: "old", tracks: []spotifyTrack{{Name: "Old"}}})
	if len(updated.(model).queue.tracks) != 0 {
		t.Fatal("stale queue accepted")
	}
}
func TestModelAddsKeyHintsToSentinels(t *testing.T) {
	for sentinel, want := range map[error]string{errNotConnected: "press c to connect Spotify", errReconnect: "press c to reconnect", errSignInTimeout: "press c to try again"} {
		if strings.Contains(sentinel.Error(), "press ") {
			t.Error("API error embeds UI wording")
		}
		m := playingModel()
		m.picker = pickerResults
		updated, _ := m.Update(searchMsg{id: m.searchID, err: fmt.Errorf("search: %w", sentinel)})
		if !strings.Contains(updated.(model).errorText, want) {
			t.Errorf("missing %q", want)
		}
	}
}
func tokenServer(t *testing.T, hits *atomic.Int32) *oauth2.Config {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(50 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"fresh","token_type":"Bearer","expires_in":3600,"refresh_token":"refresh"}`)
	}))
	t.Cleanup(server.Close)
	return &oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{TokenURL: server.URL, AuthStyle: oauth2.AuthStyleInParams}}
}
func TestConcurrentCallersRefreshAnExpiredTokenOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := saveToken(&oauth2.Token{AccessToken: "stale", RefreshToken: "refresh", Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	config := tokenServer(t, &hits)
	var group sync.WaitGroup
	for range 5 {
		group.Add(1)
		go func() {
			defer group.Done()
			token, err := refreshedToken(context.Background(), config)
			if err != nil || token == nil || token.AccessToken != "fresh" {
				t.Errorf("refresh = %v, %v", token, err)
			}
		}()
	}
	group.Wait()
	if hits.Load() != 1 {
		t.Fatalf("token endpoint hit %d times", hits.Load())
	}
}
func TestValidTokenIsNotRefreshedOrRewritten(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := saveToken(&oauth2.Token{AccessToken: "valid", RefreshToken: "refresh", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	path, _ := tokenPath()
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	token, err := refreshedToken(context.Background(), tokenServer(t, &hits))
	if err != nil || token.AccessToken != "valid" || hits.Load() != 0 {
		t.Fatalf("token=%v err=%v hits=%d", token, err, hits.Load())
	}
	info, err := os.Stat(path)
	if err != nil || !info.ModTime().Equal(past) {
		t.Fatal("unchanged token was rewritten")
	}
}
func TestMissingTokenNeedsSignInOnlyWhenAllowed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MUZE_SPOTIFY_CLIENT_ID", "id")
	if _, err := spotifyAccessToken(context.Background(), false); !errors.Is(err, errNotConnected) {
		t.Fatalf("queue call = %v; want errNotConnected", err)
	}
}
