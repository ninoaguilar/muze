package main

import (
	tea "charm.land/bubbletea/v2"
	"testing"
)

func TestPlayerKeyboardShortcuts(t *testing.T) {
	for _, tc := range []struct {
		code rune
		want action
	}{{tea.KeyLeft, prevTrack}, {tea.KeyRight, nextTrack}} {
		fake := &fakePlayer{changed: true}
		m := playingModel()
		m.player = fake
		updated, cmd := m.Update(tea.KeyPressMsg{Code: tc.code})
		if cmd == nil || !updated.(model).busy {
			t.Fatal("arrow did not start playback command")
		}
		cmd()
		if len(fake.acted) != 1 || fake.acted[0] != tc.want {
			t.Errorf("key %v performed %v, want %v", tc.code, fake.acted, tc.want)
		}
	}
	for _, tc := range []struct {
		key  string
		want pickerMode
	}{{"p", pickerPlaylists}, {"s", pickerSearch}, {"o", pickerLink}} {
		m := playingModel()
		fake := &fakePlayer{}
		m.player = fake
		updated, _ := m.Update(tea.KeyPressMsg{Code: []rune(tc.key)[0], Text: tc.key})
		if updated.(model).picker != tc.want || updated.(model).busy {
			t.Errorf("%s should open picker %v without playback", tc.key, tc.want)
		}
	}
}
