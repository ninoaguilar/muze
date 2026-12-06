package tui

import (
	"muze/internal/playback"
	"muze/internal/spotify"
)

type spotifyStatus = playback.Status
type action = playback.Action

const (
	playPause   = playback.PlayPause
	nextTrack   = playback.NextTrack
	prevTrack   = playback.PreviousTrack
	volumeUp    = playback.VolumeUp
	volumeDn    = playback.VolumeDown
	selectTrack = playback.SelectTrack
)

func parseTrackURI(value string) (string, error) { return spotify.ParseTrackURI(value) }
func looksLikeTrackLink(value string) bool       { return spotify.LooksLikeTrackLink(value) }

type player interface {
	Status() (spotifyStatus, error)
	Perform(action, spotifyStatus) (spotifyStatus, bool, error)
	Play(string, spotifyStatus) (spotifyStatus, bool, error)
}
type command struct {
	action action

	keys []string
}

var commands = []command{
	{playPause, []string{"space"}},
	{nextTrack, []string{"right"}},
	{prevTrack, []string{"left"}},
	{volumeUp, []string{"+", "="}},
	{volumeDn, []string{"-"}},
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
