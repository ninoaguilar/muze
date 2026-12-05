package main

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type pickerMode uint8

const (
	pickerClosed pickerMode = iota
	pickerSearch
	pickerLink
	pickerResults
	pickerPlaylists
)

type tickMsg struct{}
type statusMsg struct {
	generation int
	status     spotifyStatus
	err        error
}
type actionMsg struct {
	kind    action
	status  spotifyStatus
	changed bool
	err     error
}
type searchMsg struct {
	id     int
	tracks []spotifyTrack
	err    error
}
type authMsg struct{ err error }
type startupAuthMsg struct{ err error }
type queueMsg struct {
	uri    string
	tracks []spotifyTrack
	err    error
}
type queueState struct {
	tracks []spotifyTrack
	err    error
	uri    string
	at     time.Time
	busy   bool
}
type pickerText struct{ placeholder, title, subtitle, footer, enter string }

var pickerLabels = map[pickerMode]pickerText{
	pickerSearch:    {"Song, artist, or Spotify track link", "› FIND MUSIC", "Search for a song or artist", "SPOTIFY SEARCH", "SEARCH"},
	pickerLink:      {"https://open.spotify.com/track/...", "› PASTE TRACK URL", "Paste an open.spotify.com track link", "SPOTIFY TRACK URL", "PLAY TRACK"},
	pickerResults:   {title: "› FIND MUSIC", footer: "↑/↓ CHOOSE   ENTER PLAY   ESC CLOSE"},
	pickerPlaylists: {"Playlist name or owner (empty shows all)", "› MY PLAYLISTS", "Search playlists you own or follow", "YOUR SPOTIFY LIBRARY", "FIND PLAYLISTS"},
}

type model struct {
	player                      player
	status                      spotifyStatus
	loaded, busy, polling       bool
	statusErr                   error
	errorText, note             string
	generation, width, height   int
	picker                      pickerMode
	input                       textinput.Model
	query                       string
	results                     []spotifyTrack
	selected                    int
	searching, authorizing      bool
	searchID                    int
	queue                       queueState
	authScreen, authChecking    bool
	authClientID                bool
	resultKind                  resultKind
	playlistName, playlistQuery string
	playlistItems               []spotifyTrack
	playlistSelected            int
}

func newModel() model {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = pickerLabels[pickerSearch].placeholder
	input.CharLimit = 300
	return model{player: osascriptPlayer{}, width: 80, height: 24, input: input, authScreen: true, authChecking: true, note: "Live from the Spotify desktop app"}
}
func pollStatus(p player, generation int) tea.Cmd {
	return func() tea.Msg { status, err := p.Status(); return statusMsg{generation, status, err} }
}
func tick() tea.Cmd { return tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg{} }) }
func control(p player, kind action, before spotifyStatus) tea.Cmd {
	return func() tea.Msg {
		after, changed, err := p.Perform(kind, before)
		return actionMsg{kind, after, changed, err}
	}
}
func chooseTrack(p player, uri string, before spotifyStatus) tea.Cmd {
	return func() tea.Msg {
		after, changed, err := p.Play(uri, before)
		return actionMsg{selectTrack, after, changed, err}
	}
}
func search(query string, id int) tea.Cmd {
	return func() tea.Msg {
		tracks, err := searchSpotify(context.Background(), query)
		return searchMsg{id, tracks, err}
	}
}
func connect() tea.Cmd {
	return func() tea.Msg { return authMsg{connectSpotify(context.Background())} }
}
func loadQueue(uri string) tea.Cmd {
	return func() tea.Msg {
		tracks, err := readSpotifyQueue(context.Background())
		return queueMsg{uri, tracks, err}
	}
}
func (m model) Init() tea.Cmd {
	return func() tea.Msg { return startupAuthMsg{err: checkStartupAuth()} }
}
func (m model) typing() bool {
	return m.picker == pickerSearch || m.picker == pickerLink || m.picker == pickerPlaylists
}
func (m *model) openPicker(mode pickerMode) tea.Cmd {
	m.picker = mode
	m.errorText = ""
	m.input.SetWidth(m.inputWidth())
	m.input.Placeholder = pickerLabels[mode].placeholder
	m.resultKind = trackResults
	if mode == pickerPlaylists {
		m.resultKind = playlistResults
		m.input.SetValue(m.playlistQuery)
		return m.input.Focus()
	}
	if mode == pickerSearch {
		m.input.SetValue(m.query)
	} else {
		m.input.SetValue("")
	}
	return m.input.Focus()
}
func (m *model) closePicker() {
	m.input.Blur()
	m.picker = pickerClosed
	m.searchID++
	m.searching = false
}
func (m *model) startCommand(note string) {
	m.generation++
	m.busy = true
	m.errorText = ""
	m.note = note
}
func (m *model) beginTrack(uri string) tea.Cmd {
	m.closePicker()
	m.startCommand("Selecting track in Spotify...")
	return chooseTrack(m.player, uri, m.status)
}
func (m *model) startPoll() tea.Cmd { m.polling = true; return pollStatus(m.player, m.generation) }
func (m model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(m.inputWidth())
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.authScreen {
			return m.updateAuth(msg)
		}
		if m.typing() {
			return m.updateInput(msg)
		}
		return m.updateBrowse(msg)
	case tickMsg:
		if m.authScreen {
			return m, nil
		}
		if m.busy || m.polling {
			return m, tick()
		}
		return m, tea.Batch(m.startPoll(), tick())
	case statusMsg:
		m.polling = false
		if msg.generation != m.generation || m.busy {
			return m, nil
		}
		m.statusErr = msg.err
		if msg.err == nil {
			m.status = msg.status
			m.loaded = true
			if m.status.URL != m.queue.uri {
				m.queue = queueState{uri: m.queue.uri, at: m.queue.at}
			}
			if m.status.URL != "" && !m.queue.busy && (m.status.URL != m.queue.uri || time.Since(m.queue.at) > 20*time.Second) {
				m.queue.uri = m.status.URL
				m.queue.at = time.Now()
				m.queue.busy = true
				return m, loadQueue(m.queue.uri)
			}
		}
	case actionMsg:
		m.busy = false
		if msg.err != nil {
			m.errorText = spotifyMessage(msg.err)
			m.note = "Spotify command failed"
			return m, nil
		}
		m.status = msg.status
		m.loaded = true
		m.statusErr = nil
		m.errorText = ""
		m.note = actionNote(msg, m.status)
		return m, m.startPoll()
	case searchMsg:
		if msg.id != m.searchID || m.picker != pickerResults {
			return m, nil
		}
		m.searching = false
		if msg.err != nil {
			m.errorText = spotifyMessage(msg.err)
			return m, nil
		}
		m.results = msg.tracks
		m.errorText = ""
		m.note = fmt.Sprintf("Found %d tracks", len(msg.tracks))
		m.queue.at = time.Time{}
	case libraryMsg:
		if msg.id != m.searchID || m.picker != pickerResults {
			return m, nil
		}
		m.searching = false
		m.resultKind = msg.kind
		if msg.err != nil {
			m.errorText = spotifyMessage(msg.err)
			return m, nil
		}
		m.results = msg.items
		m.selected = 0
		m.playlistName = msg.name
		m.errorText = ""
		if msg.kind == playlistResults {
			m.playlistItems = msg.items
		}
	case startupAuthMsg:
		m.authChecking = false
		if msg.err == nil {
			m.authScreen = false
			return m, tea.Batch(m.startPoll(), tick())
		}
		// Open browser sign-in once per startup when credentials are absent or
		// rejected. Failures stay on screen for an explicit retry.
		if errors.Is(msg.err, errNotConnected) || errors.Is(msg.err, errReconnect) {
			cmd := m.beginSignIn()
			return m, cmd
		}
		m.errorText = msg.err.Error()
	case authMsg:
		m.authorizing = false
		if msg.err != nil {
			m.errorText = spotifyMessage(msg.err)
		} else {
			wasAuthScreen := m.authScreen
			m.authScreen = false
			m.errorText = ""
			m.note = "Spotify search is connected"
			m.queue = queueState{}
			if wasAuthScreen {
				return m, tea.Batch(m.startPoll(), tick())
			}
			return m, m.startPoll()
		}
	case queueMsg:
		if msg.uri == m.queue.uri {
			m.queue.busy = false
			m.queue.err = msg.err
			m.queue.tracks = msg.tracks
		}
	default:
		// Forward cursor blink messages as well as keystrokes to the text input.
		if m.typing() || m.authClientID {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(message)
			return m, cmd
		}
	}
	return m, nil
}
func spotifyMessage(err error) string {
	switch {
	case errors.Is(err, errNotConnected):
		return err.Error() + "; press c to connect Spotify"
	case errors.Is(err, errReconnect):
		return err.Error() + "; press c to reconnect"
	case errors.Is(err, errSignInTimeout):
		return err.Error() + "; press c to try again"
	}
	return err.Error()
}
func actionNote(msg actionMsg, status spotifyStatus) string {
	if !msg.changed {
		return "Spotify reported no change"
	}
	switch msg.kind {
	case playPause:
		return "Confirmed: Spotify is " + status.State
	case volumeUp, volumeDn:
		return fmt.Sprintf("Confirmed: Spotify volume is %d%%", status.Volume)
	case selectTrack:
		return "Confirmed: Spotify is playing " + status.Title
	}
	return "Confirmed: Spotify changed tracks"
}
func (m model) updateInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab":
		if m.picker == pickerSearch {
			return m, m.openPicker(pickerPlaylists)
		}
		if m.picker == pickerPlaylists {
			return m, m.openPicker(pickerSearch)
		}
	case "esc":
		m.closePicker()
		return m, nil
	case "enter":
		value := strings.TrimSpace(m.input.Value())
		if value == "" && m.picker != pickerPlaylists {
			return m, nil
		}
		if m.picker == pickerLink || (m.picker == pickerSearch && looksLikeTrackLink(value)) {
			uri, err := parseTrackURI(value)
			if err != nil {
				m.errorText = err.Error()
				return m, nil
			}
			if m.busy {
				return m, nil
			}
			return m, m.beginTrack(uri)
		}
		playlists := m.picker == pickerPlaylists
		m.query = value
		m.input.Blur()
		m.picker = pickerResults
		m.results = nil
		m.selected = 0
		m.searching = true
		m.searchID++
		m.errorText = ""
		m.note = "Searching Spotify; your browser may open for sign in..."
		if playlists {
			m.playlistQuery = value
			m.resultKind = playlistResults
			m.note = "Loading your playlists; Spotify may ask for playlist access..."
			return m, searchLibrary(value, m.searchID)
		}
		m.resultKind = trackResults
		return m, search(value, m.searchID)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.errorText = ""
	return m, cmd
}
func (m model) updateBrowse(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "q" || key == "esc" {
		if m.picker == pickerClosed {
			return m, tea.Quit
		}
		m.closePicker()
		return m, nil
	}
	switch key {
	case "p":
		return m, m.openPicker(pickerPlaylists)
	case "backspace":
		if m.picker == pickerResults && m.resultKind == playlistTrackResults {
			m.searchID++
			m.searching = false
			m.resultKind = playlistResults
			m.results = m.playlistItems
			m.selected = m.playlistSelected
			m.query = m.playlistQuery
			m.errorText = ""
		}
		return m, nil
	case "s":
		return m, m.openPicker(pickerSearch)
	case "o":
		return m, m.openPicker(pickerLink)
	case "c":
		if m.authorizing || m.searching {
			return m, nil
		}
		m.authorizing = true
		m.note = "Opening Spotify sign in in your browser..."
		m.errorText = ""
		return m, connect()
	case "up", "k":
		if m.picker == pickerResults && len(m.results) > 0 {
			m.selected = max(0, m.selected-1)
		}
		return m, nil
	case "down", "j":
		if m.picker == pickerResults && len(m.results) > 0 {
			m.selected = min(len(m.results)-1, m.selected+1)
		}
		return m, nil
	case "enter":
		if m.picker == pickerResults && len(m.results) > 0 && !m.busy {
			if m.resultKind == playlistResults {
				item := m.results[m.selected]
				m.playlistSelected = m.selected
				m.playlistName = item.Name
				m.resultKind = playlistTrackResults
				m.searchID++
				m.searching = true
				m.results = nil
				m.errorText = ""
				return m, openPlaylist(item, m.searchID)
			}
			return m, m.beginTrack(m.results[m.selected].URI)
		}
	case "r":
		if !m.busy && !m.polling {
			m.queue.at = time.Time{}
			return m, m.startPoll()
		}
		return m, nil
	}
	if !m.loaded || m.busy {
		return m, nil
	}
	kind, ok := keyActions[key]
	if !ok {
		return m, nil
	}
	m.startCommand("Sending command to Spotify...")
	return m, control(m.player, kind, m.status)
}
