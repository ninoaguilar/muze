package main

import (
	"muze/internal/playback"
	"muze/internal/spotify/desktop"

	"flag"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func summary(status spotifyStatus) string {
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
	set := map[string]*bool{}
	for _, c := range commands {
		if c.flag != "" {
			set[c.flag] = flag.Bool(c.flag, false, c.help)
		}
	}
	flag.Parse()
	real := playback.NewService(desktop.Player{})
	var run func(spotifyStatus) (spotifyStatus, bool, error)
	selected := 0
	if *showStatus {
		selected++
	}
	for _, c := range commands {
		if c.flag != "" && *set[c.flag] {
			selected++
			run = func(before spotifyStatus) (spotifyStatus, bool, error) { return real.Perform(c.action, before) }
		}
	}
	if *play != "" {
		selected++
		run = func(before spotifyStatus) (spotifyStatus, bool, error) { return real.Play(*play, before) }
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
	app := newModel(real)
	app.ui.audio = &audioSpectrum{}
	_, err := tea.NewProgram(app).Run()
	app.ui.audio.close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
