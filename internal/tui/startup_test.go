package tui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/oauth2"

	"muze/internal/spotify/webapi"
)

func TestStartupWithoutTokenShowsAuth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MUZE_SPOTIFY_CLIENT_ID", "test-id")
	m := newModel(&fakePlayer{})
	updated, cmd := m.Update(startupAuthMsg{err: checkStartupAuth()})
	m = updated.(model)
	if !m.authScreen || m.authChecking || !m.authorizing || cmd == nil {
		t.Fatal("missing token should automatically start browser sign-in")
	}
	view := ansi.Strip(m.render())
	for _, label := range []string{"CONNECT SPOTIFY", "Opening Spotify sign-in", "token is saved automatically"} {
		if !strings.Contains(view, label) {
			t.Errorf("auth screen missing %q", label)
		}
	}
	updated, duplicate := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if duplicate != nil {
		t.Fatal("enter launched duplicate sign-in while waiting")
	}
	updated, _ = updated.(model).Update(authMsg{err: errors.New("Sign-in cancelled")})
	m = updated.(model)
	if !m.authScreen || m.authorizing || !strings.Contains(m.render(), "Sign-in cancelled") {
		t.Fatal("failed sign-in should remain retryable")
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !updated.(model).authorizing || cmd == nil {
		t.Fatal("enter did not retry sign-in")
	}
	updated, cmd = m.Update(authMsg{})
	if updated.(model).authScreen || cmd == nil {
		t.Fatal("successful sign-in should open player and start polling")
	}
}

func TestMissingClientIDPromptsAndStoresInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MUZE_SPOTIFY_CLIENT_ID", "")
	m := newModel(&fakePlayer{})
	updated, _ := m.Update(startupAuthMsg{err: checkStartupAuth()})
	m = updated.(model)
	if !m.authClientID || m.authorizing || !strings.Contains(m.render(), "Paste your Spotify Client ID") {
		t.Fatal("missing client ID should focus the setup field")
	}
	m.ui.form.GetFocusedField().Focus()
	// Setup captures letters used as shortcuts rather than quitting or skipping.
	updated, _ = m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	m = updated.(model)
	if *m.ui.clientID != "c" {
		t.Fatal("setup did not accept typing")
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if !m.authClientID || len(m.ui.form.Errors()) == 0 {
		t.Fatal("invalid ID was accepted")
	}
	const clientID = "0123456789abcdef0123456789abcdef"
	m.ui.form.GetFocusedField().(*huh.Input).Value(m.ui.clientID)
	*m.ui.clientID = ""
	m.ui.form.GetFocusedField().(*huh.Input).Value(m.ui.clientID)
	updated, _ = m.Update(tea.PasteMsg{Content: clientID})
	m = updated.(model)
	if *m.ui.clientID != clientID {
		t.Fatal("client ID paste was not captured")
	}
	m.ui.form.State = huh.StateCompleted
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || !m.authorizing || m.authClientID {
		t.Fatal("valid ID did not start save and sign-in")
	}
	// Verify persistence separately so the test never launches a real browser.
	if err := webapi.SaveClientID(clientID); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(tuiConfigDir(t), "config.json"))
	if err != nil || !strings.Contains(string(config), clientID) {
		t.Fatalf("saved config = %v, %v", config, err)
	}
}

func TestStartupReusesSavedAuth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MUZE_SPOTIFY_CLIENT_ID", "test-id")
	if err := writeStartupToken(t); err != nil {
		t.Fatal(err)
	}
	m := newModel(&fakePlayer{})
	updated, cmd := m.Update(startupAuthMsg{err: checkStartupAuth()})
	if updated.(model).authScreen || cmd == nil {
		t.Fatal("saved authentication should open the player")
	}
}

func TestSkipAuthStartsDesktopPlayer(t *testing.T) {
	m := newModel(&fakePlayer{})
	m.authChecking = false
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if updated.(model).authScreen || cmd == nil {
		t.Fatal("skip should open desktop player")
	}
}

func TestAuthScreenFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {40, 12}, {60, 26}, {80, 24}, {155, 28}} {
		m := newModel(&fakePlayer{})
		m.width, m.height = size[0], size[1]
		m.authChecking = false
		m.errorText = "Spotify search needs a client ID in ~/.config/muze/config.json; see README.md"
		lines := strings.Split(m.render(), "\n")
		if len(lines) > size[1] {
			t.Errorf("%v auth screen has %d rows", size, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > size[0] {
				t.Errorf("%v auth screen overflows width", size)
			}
		}
	}
}

func tuiConfigDir(t *testing.T) string {
	t.Helper()
	dir, err := webapi.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
func writeStartupToken(t *testing.T) error {
	t.Helper()
	dir := tuiConfigDir(t)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(oauth2.Token{AccessToken: "valid", Expiry: time.Now().Add(time.Hour)})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "token.json"), data, 0600)
}
