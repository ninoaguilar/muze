package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/oauth2"
)

func TestStartupWithoutTokenShowsAuth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := newModel()
	updated, cmd := m.Update(m.Init()())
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

func TestStartupReusesSavedAuth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MUZE_SPOTIFY_CLIENT_ID", "test-id")
	if err := saveToken(&oauth2.Token{AccessToken: "valid", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m := newModel()
	updated, cmd := m.Update(m.Init()())
	if updated.(model).authScreen || cmd == nil {
		t.Fatal("saved authentication should open the player")
	}
}

func TestSkipAuthStartsDesktopPlayer(t *testing.T) {
	m := newModel()
	m.authChecking = false
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if updated.(model).authScreen || cmd == nil {
		t.Fatal("skip should open desktop player")
	}
}

func TestAuthScreenFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {40, 12}, {60, 26}, {80, 24}, {155, 28}} {
		m := newModel()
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
