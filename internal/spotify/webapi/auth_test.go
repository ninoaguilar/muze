package webapi

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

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
	dir, _ := ConfigDir()
	info, err = os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("config directory is not private")
	}
	loaded, err := loadToken()
	if err != nil || loaded.RefreshToken != "refresh" {
		t.Fatalf("token roundtrip: %v, %v", loaded, err)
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
	if _, err := spotifyAccessToken(context.Background(), false); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("queue call = %v; want ErrNotConnected", err)
	}
}
