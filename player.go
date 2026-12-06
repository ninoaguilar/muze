package main

import (
	"muze/internal/playback"
	"muze/internal/spotify/desktop"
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

func parseTrackURI(value string) (string, error) { return desktop.ParseTrackURI(value) }
func looksLikeTrackLink(value string) bool       { return desktop.LooksLikeTrackLink(value) }
func validTrackID(value string) bool             { return desktop.ValidID(value) }

type player interface {
	Status() (spotifyStatus, error)
	Perform(action, spotifyStatus) (spotifyStatus, bool, error)
	Play(string, spotifyStatus) (spotifyStatus, bool, error)
}
type command struct {
	action     action
	flag, help string
	keys       []string
}

var commands = []command{
	{playPause, "toggle", "toggle play/pause", []string{"space"}},
	{nextTrack, "next", "play the next track", []string{"right"}},
	{prevTrack, "previous", "play the previous track", []string{"left"}},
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
