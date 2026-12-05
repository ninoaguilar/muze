package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Validate or refresh saved credentials without opening a browser at startup.
func checkStartupAuth() error {
	token, err := loadToken()
	if err != nil {
		return err
	}
	if token == nil || token.AccessToken == "" {
		return errNotConnected
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = spotifyAccessToken(ctx, false)
	return err
}

func (m model) updateAuth(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "s", "esc":
		if m.authChecking || m.authorizing {
			return m, nil
		}
		m.authScreen = false
		m.errorText = ""
		return m, tea.Batch(m.startPoll(), tick())
	case "enter", "c":
		if m.authChecking || m.authorizing {
			return m, nil
		}
		cmd := m.beginSignIn()
		return m, cmd
	}
	return m, nil
}

func (m model) authContent(width int) string {
	lines := []string{fg(amber).Bold(true).Render("CONNECT SPOTIFY")}
	switch {
	case m.authChecking:
		lines = append(lines, m.loadingLabel("Checking saved connection…"))
	case m.authorizing:
		lines = append(lines, m.loadingLabel("Opening Spotify sign-in in your browser..."), "Approve access in Spotify.", "Your token is saved automatically.", "Q QUIT")
	default:
		if m.errorText != "" {
			lines = append(lines, fg(amber).Render(clip(m.errorText, width)))
		} else {
			lines = append(lines, "Sign in to use your library.")
		}
		lines = append(lines, fg(teal).Render("Enter retry  S skip  Q quit"))
	}

	return strings.Join(lines, "\n")
}

func (m *model) beginSignIn() tea.Cmd {
	m.errorText = ""
	if _, err := spotifyOAuthConfig(); err != nil {
		return m.clientIDForm()
	}
	m.authorizing = true
	return connect()
}

func validClientID(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func saveClientID(clientID string) error {
	dir, err := muzeConfigDir()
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
