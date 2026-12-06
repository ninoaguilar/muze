package desktop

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

	"muze/internal/playback"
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

type Player struct{}

var actionScripts = map[playback.Action]string{
	playback.PlayPause:     `tell application id "com.spotify.client" to playpause`,
	playback.NextTrack:     `tell application id "com.spotify.client" to next track`,
	playback.PreviousTrack: `tell application id "com.spotify.client" to previous track`,
	playback.VolumeUp:      `tell application id "com.spotify.client" to set sound volume to (sound volume + 5)`,
	playback.VolumeDown:    `tell application id "com.spotify.client" to set sound volume to (sound volume - 5)`,
}

func runScript(parent context.Context, args ...string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("muze requires macOS and the Spotify desktop app")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", args...).Output()
	if err != nil {
		if parent.Err() != nil {
			return "", parent.Err()
		}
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
func (Player) Status(ctx context.Context) (playback.Status, error) {
	output, err := runScript(ctx, "-l", "JavaScript", "-e", statusScript)
	if err != nil {
		return playback.Status{}, err
	}
	var status playback.Status
	if err := json.Unmarshal([]byte(output), &status); err != nil {
		return playback.Status{}, fmt.Errorf("Spotify returned unreadable status: %w", err)
	}
	return status, nil
}
func ValidID(id string) bool {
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
func LooksLikeTrackLink(value string) bool {
	return strings.HasPrefix(value, "spotify:") || strings.Contains(value, "spotify.com/")
}
func ParseTrackURI(input string) (string, error) {
	value := strings.TrimSpace(input)
	if id, ok := strings.CutPrefix(value, "spotify:track:"); ok {
		if ValidID(id) {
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
	if len(parts) != 2 || parts[0] != "track" || !ValidID(parts[1]) {
		return "", errors.New("the link must point to a Spotify track")
	}
	return "spotify:track:" + parts[1], nil
}
func (Player) Send(ctx context.Context, kind playback.Action) error {
	script, ok := actionScripts[kind]
	if !ok {
		return fmt.Errorf("unknown Spotify action: %s", kind)
	}
	_, err := runScript(ctx, "-e", script)
	return err
}

func (Player) SendTrack(ctx context.Context, uri string) (string, error) {
	validated, err := ParseTrackURI(uri)
	if err != nil {
		return "", err
	}
	_, err = runScript(ctx, "-e", `tell application id "com.spotify.client" to play track "`+validated+`"`)
	return validated, err
}
