package main

import (
	"context"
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
		m.authorizing = true
		m.errorText = ""
		return m, connect()
	}
	return m, nil
}

func (m model) authContent(width int) string {
	lines := []string{
		fg(amber).Bold(true).Render("● MUZE"), "",
		fg(white).Bold(true).Render("CONNECT SPOTIFY"), "",
		"Sign in to search music and see your upcoming queue.",
		"Playback uses the Spotify desktop app on this Mac.", "",
	}
	switch {
	case m.authChecking:
		lines = append(lines, "Checking your saved Spotify connection...")
	case m.authorizing:
		lines = append(lines, "Finish signing in in your browser.", "Waiting for Spotify...", "", "Q QUIT")
	default:
		lines = append(lines,
			fg(green).Bold(true).Render("ENTER SIGN IN   S SKIP   Q QUIT"), "",
			"First time? Set your Spotify app client ID in:",
			"~/.config/muze/config.json",
			`{"client_id":"YOUR_SPOTIFY_CLIENT_ID"}`, "",
			"Or set MUZE_SPOTIFY_CLIENT_ID before running muze.",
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
