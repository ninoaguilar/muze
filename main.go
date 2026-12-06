package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"muze/internal/playback"
	"muze/internal/spotify/desktop"
	"muze/internal/tui"
)

func summary(status playback.Status) string {
	track := status.Title
	if track == "" {
		track = "No track selected"
	}
	if status.Artist != "" {
		track += " - " + status.Artist
	}
	return strings.ToUpper(status.State) + ", " + track
}
func main() {
	showStatus := flag.Bool("status", false, "print the current Spotify status")
	play := flag.String("play", "", "play a Spotify track link or URI")
	commands := []struct {
		action     playback.Action
		flag, help string
	}{
		{playback.PlayPause, "toggle", "toggle play/pause"},
		{playback.NextTrack, "next", "play the next track"},
		{playback.PreviousTrack, "previous", "play the previous track"},
	}
	set := map[string]*bool{}
	for _, c := range commands {
		if c.flag != "" {
			set[c.flag] = flag.Bool(c.flag, false, c.help)
		}
	}
	flag.Parse()
	real := playback.NewService(desktop.Player{})
	var run func(playback.Status) (playback.Status, bool, error)
	selected := 0
	if *showStatus {
		selected++
	}
	for _, c := range commands {
		if c.flag != "" && *set[c.flag] {
			selected++
			run = func(before playback.Status) (playback.Status, bool, error) { return real.Perform(c.action, before) }
		}
	}
	if *play != "" {
		selected++
		run = func(before playback.Status) (playback.Status, bool, error) { return real.Play(*play, before) }
	}
	if selected > 1 {
		fmt.Fprintln(os.Stderr, "choose only one command")
		os.Exit(2)
	}
	if selected > 0 {
		before, err := real.Status()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *showStatus {
			fmt.Println(summary(before))
			return
		}
		after, changed, err := run(before)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(summary(after))
		if !changed {
			fmt.Fprintln(os.Stderr, "Spotify reported no change")
		}
		return
	}
	if err := tui.Run(real); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
