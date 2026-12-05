package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const statusScript = `
const spotify = Application("com.spotify.client");
let title = '', artist = '', album = '', url = '', durationMs = 0;
try {
 const track = spotify.currentTrack();
 title = String(track.name()); artist = String(track.artist());
 album = String(track.album()); url = String(track.spotifyUrl());
 durationMs = Number(track.duration());
} catch (error) {}
JSON.stringify({state: String(spotify.playerState()), title, artist, album, url, durationMs,
 positionSeconds: Number(spotify.playerPosition()), volume: Number(spotify.soundVolume())});
`

type spotifyStatus struct {
	State           string  `json:"state"`
	Title           string  `json:"title"`
	Artist          string  `json:"artist"`
	Album           string  `json:"album"`
	URL             string  `json:"url"`
	DurationMS      float64 `json:"durationMs"`
	PositionSeconds float64 `json:"positionSeconds"`
	Volume          int     `json:"volume"`
}
type action string

const (
	playPause   action = "playpause"
	nextTrack   action = "next"
	prevTrack   action = "previous"
	volumeUp    action = "volume-up"
	volumeDn    action = "volume-down"
	selectTrack action = "select-track"
)

var actionScripts = map[action]string{
	playPause: `tell application id "com.spotify.client" to playpause`,
	nextTrack: `tell application id "com.spotify.client" to next track`,
	prevTrack: `tell application id "com.spotify.client" to previous track`,
	volumeUp:  `tell application id "com.spotify.client" to set sound volume to (sound volume + 5)`,
	volumeDn:  `tell application id "com.spotify.client" to set sound volume to (sound volume - 5)`,
}

type player interface {
	Status() (spotifyStatus, error)
	Perform(action, spotifyStatus) (spotifyStatus, bool, error)
	Play(string, spotifyStatus) (spotifyStatus, bool, error)
}
type osascriptPlayer struct{}

func (osascriptPlayer) Status() (spotifyStatus, error) { return readStatus() }
func (osascriptPlayer) Perform(kind action, before spotifyStatus) (spotifyStatus, bool, error) {
	return performAction(kind, before)
}
func (osascriptPlayer) Play(uri string, before spotifyStatus) (spotifyStatus, bool, error) {
	return playTrackURI(uri, before)
}

type command struct {
	action     action
	flag, help string
	keys       []string
}

var commands = []command{
	{playPause, "toggle", "toggle play/pause", []string{"space"}},
	{nextTrack, "next", "play the next track", []string{"n", "right"}},
	{prevTrack, "previous", "play the previous track", []string{"p", "left"}},
	{volumeUp, "", "", []string{"+", "="}},
	{volumeDn, "", "", []string{"-"}},
}
var keyActions = func() map[string]action {
	byKey := map[string]action{}
	for _, c := range commands {
		for _, key := range c.keys {
			byKey[key] = c.action
		}
	}
	return byKey
}()

func runScript(args ...string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("muze requires macOS and the Spotify desktop app")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", args...).Output()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", errors.New("Spotify did not respond within 10 seconds")
		}
		var exitErr *exec.ExitError
		detail := ""
		if errors.As(err, &exitErr) {
			detail = strings.TrimSpace(string(exitErr.Stderr))
		}
		if strings.Contains(strings.ToLower(detail), "application can't be found") {
			return "", errors.New("Spotify desktop app was not found; install it with: brew install --cask spotify")
		}
		if strings.Contains(detail, "-1743") || strings.Contains(strings.ToLower(detail), "not authorized") {
			return "", errors.New("allow your terminal to control Spotify in macOS Privacy & Security > Automation")
		}
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("Spotify: %s", detail)
	}
	return strings.TrimSpace(string(output)), nil
}
func readStatus() (spotifyStatus, error) {
	output, err := runScript("-l", "JavaScript", "-e", statusScript)
	if err != nil {
		return spotifyStatus{}, err
	}
	var status spotifyStatus
	if err := json.Unmarshal([]byte(output), &status); err != nil {
		return spotifyStatus{}, fmt.Errorf("Spotify returned unreadable status: %w", err)
	}
	return status, nil
}
func hasChanged(before, after spotifyStatus, kind action) bool {
	switch kind {
	case playPause:
		return before.State != after.State
	case nextTrack, prevTrack:
		return after.URL != "" && before.URL != after.URL
	case volumeUp, volumeDn:
		return before.Volume != after.Volume
	}
	return false
}
func waitForStatus(timeout time.Duration, changed func(spotifyStatus) bool) (spotifyStatus, bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		status, err := readStatus()
		if err != nil {
			return spotifyStatus{}, false, err
		}
		if changed(status) {
			return status, true, nil
		}
		if time.Now().After(deadline) {
			return status, false, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
}
func performAction(kind action, before spotifyStatus) (spotifyStatus, bool, error) {
	script, ok := actionScripts[kind]
	if !ok {
		return before, false, fmt.Errorf("unknown Spotify action: %s", kind)
	}
	if _, err := runScript("-e", script); err != nil {
		return before, false, err
	}
	return waitForStatus(2500*time.Millisecond, func(after spotifyStatus) bool { return hasChanged(before, after, kind) })
}
func validTrackID(id string) bool {
	if len(id) != 22 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
func looksLikeTrackLink(value string) bool {
	return strings.HasPrefix(value, "spotify:") || strings.Contains(value, "spotify.com/")
}
func parseTrackURI(input string) (string, error) {
	value := strings.TrimSpace(input)
	if id, ok := strings.CutPrefix(value, "spotify:track:"); ok {
		if validTrackID(id) {
			return "spotify:track:" + id, nil
		}
		return "", errors.New("invalid Spotify track URI")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() != "open.spotify.com" {
		return "", errors.New("paste a Spotify track link or spotify:track: URI")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 3 && strings.HasPrefix(parts[0], "intl-") {
		parts = parts[1:]
	}
	if len(parts) != 2 || parts[0] != "track" || !validTrackID(parts[1]) {
		return "", errors.New("the link must point to a Spotify track")
	}
	return "spotify:track:" + parts[1], nil
}
func playTrackURI(uri string, before spotifyStatus) (spotifyStatus, bool, error) {
	validated, err := parseTrackURI(uri)
	if err != nil {
		return before, false, err
	}
	if _, err := runScript("-e", `tell application id "com.spotify.client" to play track "`+validated+`"`); err != nil {
		return before, false, err
	}
	return waitForStatus(3*time.Second, func(after spotifyStatus) bool {
		return after.URL == validated && after.State == "playing" && (before.URL != validated || before.State != "playing" || after.PositionSeconds < before.PositionSeconds-0.5 || before.PositionSeconds < 2)
	})
}
