package main

import (
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
)

type animationMsg time.Time
type uiState struct {
	playlists        list.Model
	spring           harmonica.Spring
	bars, velocities [spectrumBands]float64
	audio            *audioSpectrum
	frame            int
	spinner          spinner.Model
	progress         progress.Model
	help             help.Model
	showHelp         bool
	helpOffset       int
	observedAt       time.Time
	prefs            preferences
	form             *huh.Form
	formKind         string
	clientID         *string
	draft            *settingsDraft
}

func newUI() uiState {
	h := help.New()
	h.ShowAll = true
	h.Styles.ShortKey = fg(teal)
	h.Styles.FullKey = fg(teal)
	h.Styles.ShortDesc = fg(white)
	h.Styles.FullDesc = fg(white)
	h.Styles.ShortSeparator = fg(muted)
	h.Styles.FullSeparator = fg(muted)
	bar := progress.New(progress.WithColors(green, teal), progress.WithoutPercentage(), progress.WithFillCharacters('━', '─'))
	bar.EmptyColor = softGray
	return uiState{playlists: newPlaylistList(nil), spring: harmonica.NewSpring(harmonica.FPS(25), 14, 0.75), spinner: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(fg(amber))), progress: bar, help: h, prefs: loadPreferences()}
}

type playlistItem struct{ track spotifyTrack }

func (p playlistItem) Title() string       { return p.track.Name }
func (p playlistItem) Description() string { return p.track.Artist }
func (p playlistItem) FilterValue() string { return p.track.Name + " " + p.track.Artist }
func newPlaylistList(tracks []spotifyTrack) list.Model {
	delegate := list.NewDefaultDelegate()
	delegate.SetSpacing(0)
	delegate.Styles.NormalTitle = fg(white).PaddingLeft(2)
	delegate.Styles.NormalDesc = fg(muted).PaddingLeft(2)
	delegate.Styles.SelectedTitle = fg(white).Bold(true).BorderLeft(true).BorderStyle(lipgloss.NormalBorder()).BorderForeground(amber).PaddingLeft(1)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedTitle.Foreground(teal).Bold(false)
	delegate.Styles.FilterMatch = fg(amber).Underline(true)
	delegate.Styles.DimmedTitle = fg(muted).PaddingLeft(2)
	delegate.Styles.DimmedDesc = fg(muted).PaddingLeft(2)
	items := make([]list.Item, len(tracks))
	for i, track := range tracks {
		items[i] = playlistItem{track}
	}
	l := list.New(items, delegate, 60, 14)
	l.SetShowTitle(false)
	l.SetShowHelp(false)
	l.SetStatusBarItemName("playlist", "playlists")
	l.Styles.StatusBar = fg(muted).PaddingLeft(1)
	l.Styles.StatusEmpty = fg(muted)
	l.Styles.NoItems = fg(muted)
	l.Styles.ActivePaginationDot = fg(amber)
	l.Styles.InactivePaginationDot = fg(softGray)
	l.Styles.StatusBarActiveFilter = fg(teal)
	l.Styles.StatusBarFilterCount = fg(muted)
	l.Styles.DefaultFilterCharacterMatch = fg(amber)
	styles := l.FilterInput.Styles()
	styles.Focused.Text = fg(white)
	styles.Focused.Prompt = fg(teal)
	styles.Focused.Placeholder = fg(muted)
	styles.Cursor.Color = green
	l.FilterInput.SetStyles(styles)
	l.Styles.Filter = styles
	return l
}

func (m *model) resizePlaylistList() {
	size := m.pickerSize()
	height := size.height - 1
	if m.width < 30 || m.height < 10 || m.layout().width < 52 || m.layout().height < 12 {
		height--
	}
	m.ui.playlists.SetSize(max(1, size.width-4), max(1, height))
}

func (m model) browsingPlaylists() bool {
	return m.picker == pickerResults && m.resultKind == playlistResults && !m.searching && m.errorText == ""
}

func animationTick(reduced bool) tea.Cmd {
	delay := time.Second / 25
	if reduced {
		delay = time.Second
	}
	return tea.Tick(delay, func(t time.Time) tea.Msg { return animationMsg(t) })
}

func (m *model) animate() {
	m.ui.frame++
	if !m.ui.prefs.ReducedMotion && m.ui.frame%3 == 0 {
		m.ui.spinner, _ = m.ui.spinner.Update(m.ui.spinner.Tick())
	}
	var samples [spectrumBands]float64
	if m.ui.audio != nil {
		if m.status.State == "playing" && m.ui.prefs.Effect == "equalizer" && !m.ui.prefs.ReducedMotion && m.picker == pickerClosed && m.width >= 100 && m.height >= 23 {
			m.ui.audio.start()
			samples, _ = m.ui.audio.snapshot()
		} else {
			m.ui.audio.stop()
		}
	}
	for i := range m.ui.bars {
		target := 0.0
		if m.status.State == "playing" && m.ui.prefs.Effect == "equalizer" {
			target = samples[i]
		}
		if m.ui.prefs.ReducedMotion {
			m.ui.bars[i], m.ui.velocities[i] = 0, 0
		} else {
			m.ui.bars[i], m.ui.velocities[i] = m.ui.spring.Update(m.ui.bars[i], m.ui.velocities[i], target)
		}
	}
}

func (m model) drawPlayingEffect(lines []string, width int) {
	height := len(lines)
	if width < 64 || height < 13 || !m.loaded || m.ui.prefs.Effect == "off" || m.ui.prefs.ReducedMotion {
		return
	}
	// Leave one row after the title and metadata, which can occupy rows 0–9.
	const firstFreeRow = 11
	if m.ui.prefs.Effect == "pulse" {
		row := max(firstFreeRow, height/2)
		if m.status.State != "playing" {
			lines[row] = center(fg(muted).Render("○"), width)
			return
		}
		glyph := "●"
		if m.ui.frame%50 < 25 {
			glyph = "◉"
		}
		lines[row] = center(fg(green).Render(glyph), width)
		return
	}

	rows := min(9, height-11)
	top := max(firstFreeRow, (height-rows)/2)
	count := min(spectrumBands, max(1, (width-4)/2))
	barWidth := max(1, (width-4)/count-1)
	levels := []rune(" ▁▂▃▄▅▆▇█")
	colors := []color.Color{teal, teal, lipgloss.Color("#8ADAB1"), green}
	for row := 0; row < rows; row++ {
		var line strings.Builder
		for i := 0; i < count; i++ {
			value := m.ui.bars[i*spectrumBands/count]
			if i > 0 {
				line.WriteString("  ")
			}
			// Eighths of a cell keep the tops of the bars moving smoothly.
			units := int(math.Round(value * float64(rows*8)))
			fill := min(8, max(0, units-(rows-row-1)*8))
			line.WriteString(strings.Repeat(string(levels[fill]), barWidth))
		}
		color := colors[min(len(colors)-1, (rows-row-1)*len(colors)/rows)]
		lines[top+row] = center(fg(color).Render(line.String()), width)
	}
}

func (m model) loadingLabel(label string) string {
	if m.ui.prefs.ReducedMotion {
		return label
	}
	return m.ui.spinner.View() + " " + label
}

// Advance the visual clock locally; this never adds Spotify API requests.
func (m model) displayStatus() spotifyStatus {
	status := m.status
	if status.State == "playing" && !m.ui.observedAt.IsZero() && m.statusErr == nil && !m.ui.prefs.ReducedMotion {
		status.PositionSeconds += min(2, max(0, time.Since(m.ui.observedAt).Seconds()))
		if status.DurationMS > 0 {
			status.PositionSeconds = min(status.PositionSeconds, status.DurationMS/1000)
		}
	}
	return status
}

// These bindings also drive dispatch, keeping the help screen accurate.
var uiKeys = struct{ Search, Playlists, URL, Help, Settings, Reconnect, Refresh, Quit key.Binding }{
	key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "search songs")),
	key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "playlists")),
	key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "track URL")),
	key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	key.NewBinding(key.WithKeys(","), key.WithHelp(",", "settings")),
	key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "reconnect")),
	key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
	key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
}

type helpKeys struct{ groups [][]key.Binding }

func (h helpKeys) FullHelp() [][]key.Binding { return h.groups }
func (h helpKeys) ShortHelp() []key.Binding  { return h.groups[0] }
func playbackBinding(c command) key.Binding {
	label := string(c.action)
	switch c.action {
	case playPause:
		label = "play/pause"
	case nextTrack:
		label = "next"
	case prevTrack:
		label = "previous"
	case volumeUp:
		label = "volume up"
	case volumeDn:
		label = "volume down"
	}
	return key.NewBinding(key.WithKeys(c.keys...), key.WithHelp(strings.Join(c.keys, "/"), label))
}
func (m model) helpGroups() [][]key.Binding {
	binding := func(keys, description string) key.Binding {
		return key.NewBinding(key.WithHelp(keys, description))
	}
	switch {
	case m.typing():
		submit := strings.ToLower(pickerLabels[m.picker].enter)
		keys := []key.Binding{binding("enter", submit), binding("esc", "back")}
		if m.picker != pickerLink {
			keys = append(keys, binding("tab", "songs / playlists"))
		}
		return [][]key.Binding{keys}
	case m.picker == pickerResults:
		keys := []key.Binding{binding("↑/↓ j/k", "move"), binding("esc", "back")}
		if m.resultKind == playlistResults {
			keys = append(keys, binding("enter", "open playlist"), binding("/", "filter"), binding("p", "reload playlists"))
		} else {
			keys = append(keys, binding("enter", "play track"), uiKeys.Search)
		}
		return [][]key.Binding{keys, {uiKeys.Quit}}
	default:
		var playback []key.Binding
		for _, c := range commands {
			playback = append(playback, playbackBinding(c))
		}
		return [][]key.Binding{playback,
			{uiKeys.Search, uiKeys.Playlists, uiKeys.URL, uiKeys.Refresh},
			{uiKeys.Settings, uiKeys.Reconnect, uiKeys.Help, uiKeys.Quit}}
	}
}

func (m model) helpRows(width int) []string {
	h := m.ui.help
	h.SetWidth(width)
	groups := m.helpGroups()
	if width >= 62 {
		return strings.Split(h.View(helpKeys{groups}), "\n")
	}
	var rows []string
	for _, group := range groups {
		for _, binding := range group {
			rows = append(rows, h.ShortHelpView([]key.Binding{binding}))
		}
	}
	return rows
}

func (m model) helpWindow() (rows []string, visible int) {
	width, height := modalSize(m.width, m.height)
	return m.helpRows(width), max(1, height-2)
}

func (m model) helpContent() string {
	rows, visible := m.helpWindow()
	start := min(m.ui.helpOffset, max(0, len(rows)-visible))
	footer := "Esc back"
	if len(rows) > visible {
		footer = "↑↓ scroll  Esc back"
	}
	return strings.Join(append(append([]string{fg(amber).Bold(true).Render("MUZE / HELP")}, rows[start:min(len(rows), start+visible)]...), fg(muted).Render(footer)), "\n")
}

func modalSize(width, height int) (int, int) {
	if width < 52 || height < 16 {
		return max(1, width), max(1, height)
	}
	return min(70, width-8), height - 6
}

func modal(content string, width, height int) string {
	inner, limit := modalSize(width, height)
	lines := strings.Split(content, "\n")
	if len(lines) > limit {
		lines = append(lines[:max(0, limit-1)], lines[len(lines)-1])
	}
	content = fitScreen(strings.Join(lines, "\n"), inner, limit)
	if width < 52 || height < 16 {
		return fitScreen(content, width, height)
	}
	box := lipgloss.NewStyle().Width(inner).Padding(1, 2).Border(lipgloss.RoundedBorder()).BorderForegroundBlend(amber, teal).Background(deep).Render(content)
	return fitScreen(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box, lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(deep))), width, height)
}
