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
	if m.authClientID {
		switch msg.String() {
		case "esc":
			m.authClientID = false
			m.input.Blur()
			return m, nil
		case "enter":
			clientID := strings.TrimSpace(m.input.Value())
			if !validClientID(clientID) {
				m.errorText = "Paste the 32-character Client ID from Spotify app settings."
				return m, nil
			}
			m.authClientID = false
			m.input.Blur()
			m.authorizing = true
			m.errorText = ""
			return m, func() tea.Msg {
				if err := saveClientID(clientID); err != nil {
					return authMsg{err: err}
				}
				return authMsg{err: connectSpotify(context.Background())}
			}
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.errorText = ""
		return m, cmd
	}
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "s":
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
	lines := []string{
		fg(amber).Bold(true).Render("● MUZE"), "",
		fg(white).Bold(true).Render("CONNECT SPOTIFY"), "",
		"Sign in once. Muze remembers your connection.", "",
	}
	switch {
	case m.authChecking:
		lines = append(lines, "Checking your saved Spotify connection...")
	case m.authorizing:
		lines = append(lines, "Opening Spotify sign-in in your browser...", "Approve access, then return here.", "Your token is saved automatically.", "", "Q QUIT")
	case m.authClientID:
		lines = append(lines, "Paste your Spotify Client ID:", "", m.input.View(), "",
			"ENTER SAVE & SIGN IN   ESC BACK", "", "In your Spotify app, register this redirect URI:", spotifyRedirectURL,
			"Your Client ID and login will be saved automatically.")
	default:
		lines = append(lines,
			fg(green).Bold(true).Render("ENTER RETRY   S SKIP   Q QUIT"), "",
			"If needed, we'll ask you to paste your Client ID here.", "",
			"Register this redirect URI in your Spotify app:",
			spotifyRedirectURL,
		)
	}
	if m.errorText != "" {
		lines = append(lines, "", fg(amber).Render(m.errorText))
	}
	for i := range lines {
		lines[i] = clip(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

func (m *model) beginSignIn() tea.Cmd {
	m.errorText = ""
	if _, err := spotifyOAuthConfig(); err != nil {
		m.authClientID = true
		m.input.SetValue("")
		m.input.Placeholder = "Spotify app Client ID"
		m.input.SetWidth(max(1, min(48, m.width-12)))
		return m.input.Focus()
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
