package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The supplied running-app photograph is the reference for the wide layout.
func TestReferencePlayerLayout(t *testing.T) {
	m := queuedModel(180, 46)
	m.status = spotifyStatus{State: "playing", Title: "Underground", Artist: "Eminem", Album: "Relapse: Refill", DurationMS: 371000, PositionSeconds: 90, Volume: 100}
	m.note = "Confirmed: Spotify changed tracks"
	m.queue.tracks = []spotifyTrack{
		{Name: "It Ain't Nothin' But Music", Artist: "D12"},
		{Name: "Scary Movies", Artist: "Bad Meets Evil"},
		{Name: "MADARA (with Eminem)", Artist: "EZ MIL, Eminem, Neil Kaplan, Hideyoshi"},
		{Name: "Last One Standing (feat. Polo G, Mozzy...", Artist: "Skylar Grey, Polo G, Mozzy, Eminem"},
		{Name: "Throw That", Artist: "Slaughterhouse, Eminem"},
		{Name: "Darkside/Gone", Artist: "Dr. Dre, Mez, Marsha Ambrosius, Kendrick..."},
		{Name: "Ruff Ryders' Anthem", Artist: "DMX"},
		{Name: "Shook Ones, Pt. II", Artist: "Mobb Deep"},
		{Name: "Heat", Artist: "50 Cent"},
		{Name: "Hands On You", Artist: "Obie Trice, Eminem"},
		{Name: "Yah Yah (feat. Royce Da 5'9\", Black Thought...)", Artist: "Eminem, Royce Da 5'9\", Black Thought, Q..."},
		{Name: "6 In The Morning", Artist: "D12"},
		{Name: "A Kiss", Artist: "Bad Meets Evil"},
		{Name: "Martians Vs Goblins", Artist: "The Game, Lil Wayne, Tyler, The Creator"},
		{Name: "Ten Crack Commandments - 2014 Remaster", Artist: "The Notorious B.I.G."},
		{Name: "Our House", Artist: "Slaughterhouse, Eminem, Skylar Grey"},
	}
	view := ansi.Strip(m.render())
	for _, label := range []string{"YOUR MUSIC, YOUR TERMINAL", "● PLAYING", "NOW PLAYING", "SPOTIFY DESKTOP", "Relapse: Refill", "SPACE Ⅱ PAUSE", "100%", "FIND SOMETHING NEW WITH /", "16 Our House", "SPOTIFY QUEUE", "1:30", "6:11", "Confirmed: Spotify changed tracks"} {
		if !strings.Contains(view, label) {
			t.Errorf("reference player is missing %q", label)
		}
	}
	lines := strings.Split(view, "\n")
	headlineRows := 0
	queueColumn := -1
	for _, line := range lines {
		if strings.Count(line, "█") > 20 {
			headlineRows++
		}
		if i := strings.Index(line, "UP NEXT"); i >= 0 {
			queueColumn = i
		}
	}
	if headlineRows < 5 {
		t.Error("reference player lost its five-row block headline")
	}
	if queueColumn < 120 {
		t.Error("reference queue should occupy the right quarter of the wide player")
	}
	t.Log("Reference player preview:\n" + view)
}
