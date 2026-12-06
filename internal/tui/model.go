package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"muze/internal/playback"
	"muze/internal/spotify/webapi"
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
type pickerText struct{ placeholder, title, enter string }

var pickerLabels = map[pickerMode]pickerText{
	pickerSearch:    {"Song, artist, or Spotify track link", "› FIND MUSIC", "SEARCH"},
	pickerLink:      {"https://open.spotify.com/track/...", "› PASTE TRACK URL", "PLAY TRACK"},
	pickerPlaylists: {"Playlist name or owner (empty shows all)", "› MY PLAYLISTS", "FIND PLAYLISTS"},
}

type model struct {
	ui                          uiState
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

func newModel(p player) model {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = pickerLabels[pickerSearch].placeholder
	input.CharLimit = 300
	styles := input.Styles()
	styles.Focused.Text = fg(white)
	styles.Focused.Prompt = fg(teal)
	styles.Focused.Placeholder = fg(muted)
	styles.Blurred.Text = fg(white)
	styles.Blurred.Prompt = fg(teal)
	styles.Blurred.Placeholder = fg(muted)
	styles.Cursor.Color = green
	input.SetStyles(styles)
	return model{ui: newUI(), player: p, width: 80, height: 24, input: input, authScreen: true, authChecking: true, note: "Live from the Spotify desktop app"}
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
		tracks, err := webapi.Search(context.Background(), query)
		return searchMsg{id, tracks, err}
	}
}
func connect() tea.Cmd {
	return func() tea.Msg { return authMsg{webapi.Connect(context.Background())} }
}
func loadQueue(uri string) tea.Cmd {
	return func() tea.Msg {
		tracks, err := webapi.Queue(context.Background())
		return queueMsg{uri, tracks, err}
	}
}
func (m model) Init() tea.Cmd {
	return tea.Batch(func() tea.Msg { return startupAuthMsg{err: checkStartupAuth()} }, animationTick(m.ui.prefs.ReducedMotion))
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
	m.polling = false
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
	if m.ui.form != nil {
		switch message.(type) {
		case animationMsg, tickMsg, statusMsg, actionMsg, searchMsg, libraryMsg, authMsg, queueMsg, startupAuthMsg, settingsSavedMsg:
			// Background events continue while a form is open.
		default:
			if key, ok := message.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
				return m, tea.Quit
			}
			if size, ok := message.(tea.WindowSizeMsg); ok {
				m.width, m.height = size.Width, size.Height
				m.input.SetWidth(m.inputWidth())
				m.resizePlaylistList()
				m.resizeForm()
			}
			return m.updateForm(message)
		}
	}
	switch msg := message.(type) {
	case animationMsg:
		m.animate()
		return m, animationTick(m.ui.prefs.ReducedMotion)
	case settingsSavedMsg:
		if msg.err != nil {
			m.errorText = "Could not save settings: " + msg.err.Error()
			return m, nil
		}
		m.ui.prefs = msg.prefs
		m.note = "Settings saved"
		if msg.account == "clientID" {
			m.authScreen = true
			return m, m.clientIDForm()
		}
		if msg.account == "reconnect" {
			m.authorizing = true
			m.note = "Opening Spotify sign-in in your browser..."
			return m, connect()
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(m.inputWidth())
		m.resizePlaylistList()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.ui.showHelp {
			rows, visible := m.helpWindow()
			switch msg.String() {
			case "q":
				return m, tea.Quit
			case "?", "esc":
				m.ui.showHelp = false
			case "up", "k":
				m.ui.helpOffset = max(0, m.ui.helpOffset-1)
			case "down", "j":
				m.ui.helpOffset = min(max(0, len(rows)-visible), m.ui.helpOffset+1)
			}
			return m, nil
		}
		if m.browsingPlaylists() && m.ui.playlists.SettingFilter() {
			var cmd tea.Cmd
			m.ui.playlists, cmd = m.ui.playlists.Update(msg)
			return m, cmd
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
		if msg.generation != m.generation || m.busy {
			return m, nil
		}
		m.polling = false
		m.statusErr = msg.err
		if msg.err == nil {
			m.status = msg.status
			m.ui.observedAt = time.Now()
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
			var verification *playback.VerificationError
			if errors.As(msg.err, &verification) {
				m.note = "Spotify command sent; status unverified"
				return m, m.startPoll()
			}
			m.note = "Spotify command failed"
			return m, nil
		}
		m.status = msg.status
		m.ui.observedAt = time.Now()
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
			m.ui.playlists = newPlaylistList(msg.items)
			m.resizePlaylistList()
		}
	case startupAuthMsg:
		m.authChecking = false
		if msg.err == nil {
			m.authScreen = false
			return m, tea.Batch(m.startPoll(), tick())
		}
		// Open browser sign-in once per startup when credentials are absent or
		// rejected. Failures stay on screen for an explicit retry.
		if errors.Is(msg.err, webapi.ErrNotConnected) || errors.Is(msg.err, webapi.ErrReconnect) {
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
		if m.browsingPlaylists() {
			var cmd tea.Cmd
			m.ui.playlists, cmd = m.ui.playlists.Update(message)
			return m, cmd
		}
	}
	return m, nil
}
func spotifyMessage(err error) string {
	switch {
	case errors.Is(err, webapi.ErrNotConnected):
		return err.Error() + "; press c to connect Spotify"
	case errors.Is(err, webapi.ErrReconnect):
		return err.Error() + "; press c to reconnect"
	case errors.Is(err, webapi.ErrSignInTimeout):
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
	if m.browsingPlaylists() {
		navigate := key == "up" || key == "down" || key == "j" || key == "k" || key == "pgup" || key == "pgdown" || key == "home" || key == "end" || key == "/" || key == "esc" && m.ui.playlists.IsFiltered()
		if navigate {
			var cmd tea.Cmd
			m.ui.playlists, cmd = m.ui.playlists.Update(msg)
			return m, cmd
		}
	}
	switch key {
	case uiKeys.Quit.Keys()[0]:
		return m, tea.Quit
	case uiKeys.Help.Keys()[0]:
		m.ui.showHelp = true
		m.ui.helpOffset = 0
		return m, nil
	case uiKeys.Settings.Keys()[0]:
		if m.authorizing {
			return m, nil
		}
		return m, m.openSettings()
	case uiKeys.Playlists.Keys()[0]:
		return m, m.listPlaylists()
	case "esc", "backspace":
		if m.picker == pickerResults && m.resultKind == playlistTrackResults {
			m.searchID++
			m.searching = false
			m.resultKind = playlistResults
			m.results = m.playlistItems
			m.selected = m.playlistSelected
			m.query = m.playlistQuery
			m.errorText = ""
		} else if key == "esc" && m.picker != pickerClosed {
			if m.picker == pickerResults && m.resultKind == trackResults && m.query != "" {
				m.closePicker()
				return m, m.openPicker(pickerSearch)
			}
			m.closePicker()
		}
		return m, nil
	case uiKeys.Search.Keys()[0]:
		return m, m.openPicker(pickerSearch)
	case uiKeys.URL.Keys()[0]:
		return m, m.openPicker(pickerLink)
	case uiKeys.Reconnect.Keys()[0]:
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
				if selected, ok := m.ui.playlists.SelectedItem().(playlistItem); ok {
					item = selected.track
				} else if m.ui.playlists.IsFiltered() {
					return m, nil
				}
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
	case uiKeys.Refresh.Keys()[0]:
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
