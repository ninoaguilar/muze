package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"muze/internal/spotify/webapi"
)

// Validate or refresh saved credentials without opening a browser at startup.
func checkStartupAuth() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return webapi.CheckConnection(ctx)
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
	if !webapi.HasClientID() {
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
