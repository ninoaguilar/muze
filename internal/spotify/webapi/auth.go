package webapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

var (
	ErrNotConnected = errors.New("Spotify is not connected")

	ErrSignInTimeout = errors.New("Spotify sign in timed out")
)

const RedirectURL = "http://127.0.0.1:19872/login"

type spotifyConfig struct {
	ClientID string `json:"client_id"`
}

func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "muze"), nil
}
func spotifyOAuthConfig() (*oauth2.Config, error) {
	clientID := strings.TrimSpace(os.Getenv("MUZE_SPOTIFY_CLIENT_ID"))
	if clientID == "" {
		dir, err := ConfigDir()
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(dir, "config.json"))
		if err != nil {
			return nil, errors.New("Spotify search needs a client ID in ~/.config/muze/config.json; see README.md")
		}
		var config spotifyConfig
		if err := json.Unmarshal(data, &config); err != nil {
			return nil, fmt.Errorf("invalid muze config: %w", err)
		}
		clientID = strings.TrimSpace(config.ClientID)
	}
	if clientID == "" {
		return nil, errors.New("Spotify search needs a client ID in ~/.config/muze/config.json")
	}
	return &oauth2.Config{ClientID: clientID, RedirectURL: RedirectURL, Scopes: []string{"user-read-playback-state", "playlist-read-private", "playlist-read-collaborative"}, Endpoint: oauth2.Endpoint{
		AuthURL: "https://accounts.spotify.com/authorize", TokenURL: "https://accounts.spotify.com/api/token", AuthStyle: oauth2.AuthStyleInParams,
	}}, nil
}
func tokenPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "token.json"), nil
}
func loadToken() (*oauth2.Token, error) {
	path, err := tokenPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var token oauth2.Token
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, fmt.Errorf("invalid Spotify token: %w", err)
	}
	return &token, nil
}
func saveToken(token *oauth2.Token) error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(token)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".token-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "token.json"))
}

type authorizationResult struct {
	code string
	err  error
}

func authorizeSpotify(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()
	listener, err := net.Listen("tcp", "127.0.0.1:19872")
	if err != nil {
		return nil, fmt.Errorf("cannot start Spotify sign in callback on port 19872: %w", err)
	}
	defer listener.Close()
	result := make(chan authorizationResult, 1)
	send := func(outcome authorizationResult) {
		select {
		case result <- outcome:
		default:
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("state") != state {
			http.Error(w, "Invalid sign in state", http.StatusBadRequest)
			return
		}
		if message := request.URL.Query().Get("error"); message != "" {
			send(authorizationResult{err: fmt.Errorf("Spotify sign in: %s", message)})
			fmt.Fprint(w, "Spotify sign in was cancelled. You can close this tab.")
			return
		}
		code := request.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "Missing authorization code", http.StatusBadRequest)
			return
		}
		send(authorizationResult{code: code})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html><body style='font:16px system-ui;background:#101612;color:#eaf4ec;padding:3rem'><h1>muze is connected</h1>Return to your terminal. You can close this tab.</body></html>")
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go server.Serve(listener)
	defer server.Close()
	authURL := config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
	if err := exec.Command("/usr/bin/open", authURL).Run(); err != nil {
		return nil, fmt.Errorf("could not open Spotify sign in: %w", err)
	}
	deadline, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	select {
	case response := <-result:
		if response.err != nil {
			return nil, response.err
		}
		token, err := config.Exchange(deadline, response.code, oauth2.VerifierOption(verifier))
		if err != nil {
			return nil, fmt.Errorf("Spotify sign in failed: %w", err)
		}
		if err := saveToken(token); err != nil {
			return nil, fmt.Errorf("could not save Spotify connection: %w", err)
		}
		return token, nil
	case <-deadline.Done():
		return nil, ErrSignInTimeout
	}
}
func Connect(ctx context.Context) error {
	config, err := spotifyOAuthConfig()
	if err != nil {
		return err
	}
	_, err = authorizeSpotify(ctx, config)
	return err
}

var tokenMu sync.Mutex

// Re-read under the lock so concurrent callers reuse a single refresh.
func refreshedToken(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	token, err := loadToken()
	if err != nil {
		return nil, err
	}
	if token == nil {
		return nil, ErrNotConnected
	}
	fresh, err := config.TokenSource(ctx, token).Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReconnect, err)
	}
	if fresh.AccessToken != token.AccessToken {
		if err := saveToken(fresh); err != nil {
			return nil, err
		}
	}
	return fresh, nil
}
func spotifyAccessToken(ctx context.Context, allowSignIn bool) (string, error) {
	config, err := spotifyOAuthConfig()
	if err != nil {
		return "", err
	}
	token, err := refreshedToken(ctx, config)
	if errors.Is(err, ErrNotConnected) && allowSignIn {
		if _, err = authorizeSpotify(ctx, config); err == nil {
			token, err = refreshedToken(ctx, config)
		}
	}
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

func SaveClientID(clientID string) error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(spotifyConfig{ClientID: clientID})
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("could not save client ID: %w", err)
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "config.json"))
}

func CheckConnection(ctx context.Context) error {
	token, err := loadToken()
	if err != nil {
		return err
	}
	if token == nil || token.AccessToken == "" {
		return ErrNotConnected
	}
	_, err = spotifyAccessToken(ctx, false)
	return err
}

func HasClientID() bool {
	_, err := spotifyOAuthConfig()
	return err == nil
}
