package main

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"image/color"
	"math"
	"strings"
)

type layout struct{ width, height int }

func (m model) layout() layout    { return layout{min(m.width-2, 200) - 2, m.height - 4} }
func mainPaneWidth(width int) int { return width - sidePanelWidth(width) - 3 }
func (m *model) inputWidth() int {
	inner := m.layout()
	if inner.width > 100 && inner.height >= 12 {
		return max(1, mainPaneWidth(inner.width)-10)
	}
	return max(1, inner.width-10)
}

var (
	green    = lipgloss.Color("#AAD94C")
	white    = lipgloss.Color("#E6E1CF")
	muted    = lipgloss.Color("#6C7380")
	softGray = lipgloss.Color("#2D3640")
	amber    = lipgloss.Color("#E6B450")
	teal     = lipgloss.Color("#95E6CB")
	violet   = lipgloss.Color("#FFB454")
	deep     = lipgloss.Color("#0B0E14")
	panelBg  = lipgloss.Color("#0D1017")
	cardBg   = lipgloss.Color("#273747")
	trackFg  = lipgloss.Color("#9AA6B2")
)

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
func timecode(seconds float64) string {
	whole := max(0, int(seconds))
	if whole >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", whole/3600, (whole/60)%60, whole%60)
	}
	return fmt.Sprintf("%d:%02d", whole/60, whole%60)
}
func clip(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(value, width, "…")
}
func pad(value string, width int) string {
	if width <= 0 {
		return ""
	}
	value = clip(value, width)
	return value + strings.Repeat(" ", max(0, width-ansi.StringWidth(value)))
}
func center(value string, width int) string {
	return pad(strings.Repeat(" ", max(0, (width-ansi.StringWidth(value))/2))+value, width)
}
func spread(left, right string, width int) string {
	if width < 1 {
		return ""
	}
	right = clip(right, width/2)
	left = clip(left, max(0, width-ansi.StringWidth(right)-1))
	return left + strings.Repeat(" ", max(0, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}
func (m model) feedback() string {
	if m.errorText != "" {
		return m.errorText
	}
	if m.statusErr != nil {
		return m.statusErr.Error()
	}
	return m.note
}
func (m model) trackName() string {
	if !m.loaded {
		return "Waiting for Spotify..."
	}
	if m.status.Title == "" {
		return "Nothing playing"
	}
	return m.status.Title
}
func (m model) stateBadge() string {
	state := "CONNECTING"
	c := muted
	marker := "●"
	if m.loaded {
		state = strings.ToUpper(m.status.State)
		switch m.status.State {
		case "playing":
			c = green
		case "paused":
			c = amber
			marker = "○"
		}
	}
	return fg(c).Bold(true).Render(marker + " " + state)
}
func (m model) header(width int) string {
	brand := lipgloss.NewStyle().Bold(true).Foreground(deep).Background(amber).Render(" ● MUZE ")
	label := ""
	if width >= 70 {
		label = fg(muted).Render("  YOUR MUSIC, YOUR TERMINAL")
	}
	return spread(brand+label, m.stateBadge(), width)
}
func rule(width int) string { return fg(softGray).Render(strings.Repeat("─", max(0, width))) }
func frame(lines []string, width, height int) string {
	if width < 3 || height < 3 {
		return ""
	}
	iw, ih := width-2, height-2
	border := fg(softGray).Background(deep)
	background := lipgloss.NewStyle().Background(deep)
	output := []string{border.Render("╭" + strings.Repeat("─", iw) + "╮")}
	for i := 0; i < ih; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		output = append(output, border.Render("│")+background.Render(pad(line, iw))+border.Render("│"))
	}
	output = append(output, border.Render("╰"+strings.Repeat("─", iw)+"╯"))
	return strings.Join(output, "\n")
}
func (m model) heroInfo(width, height int) []string {
	lines := make([]string, max(0, height))
	if height <= 0 {
		return lines
	}
	subtle := fg(muted)
	lines[0] = center(m.playingIndicator()+fg(teal).Bold(true).Render(" NOW PLAYING")+subtle.Render(" / SPOTIFY DESKTOP"), width)
	if height >= 10 && width >= 58 {
		if title, remainder := displayHeadline(m.trackName(), width-2); title != nil {
			start := 1
			if height >= 16 {
				start = 2
			}
			for row, art := range title {
				lines[start+row] = center(fg(white).Bold(true).Render(art), width)
			}
			if remainder != "" {
				lines[start+5] = center(subtle.Render(clip(remainder, width)), width)
			}
			lines[start+6] = center(fg(green).Bold(true).Render(clip(m.status.Artist, width)), width)
			lines[start+7] = center(subtle.Render(clip(m.status.Album, width)), width)
			if height >= 16 {
				m.addHeroControls(lines, width, height)
			}
			return lines
		}
	}
	card := lipgloss.NewStyle().Background(cardBg)
	if height > 5 {
		title := wrapTitle(strings.ToUpper(m.trackName()), width-4)
		lines[2] = card.Render(strings.Repeat(" ", width))
		lines[3] = card.Foreground(white).Bold(true).Render(center(title[0], width))
		if len(title) > 1 {
			lines[4] = card.Foreground(white).Bold(true).Render(center(title[1], width))
			lines[5] = card.Foreground(teal).Render(center(clip(m.status.Artist, width-4), width))
		} else {
			lines[4] = card.Foreground(teal).Render(center(clip(m.status.Artist, width-4), width))
			lines[5] = card.Render(strings.Repeat(" ", width))
		}
	}
	if height > 7 {
		lines[7] = center(subtle.Render(clip(m.status.Album, width)), width)
	}
	if height >= 12 {
		m.addHeroControls(lines, width, height)
	}
	return lines
}
func (m model) addHeroControls(lines []string, width, height int) {
	if height < 12 {
		return
	}
	subtle := fg(muted)
	playLabel := "Ⅱ PAUSE"
	if m.status.State != "playing" {
		playLabel = "▶ PLAY"
	}
	lines[height-5] = center(subtle.Render("← PREV")+"    "+lipgloss.NewStyle().Bold(true).Foreground(deep).Background(green).Render(" SPACE "+playLabel+" ")+"    "+subtle.Render("NEXT →"), width)
	meterWidth := min(16, max(6, width-22))
	filled := 0
	if m.loaded {
		filled = int(math.Round(float64(meterWidth*min(100, max(0, m.status.Volume))) / 100))
	}
	meter := fg(teal).Render(strings.Repeat("█", filled)) + fg(softGray).Render(strings.Repeat("░", meterWidth-filled))
	lines[height-3] = center(subtle.Render("VOLUME  ")+meter+subtle.Render(fmt.Sprintf("  %d%%", m.status.Volume)), width)
	lines[height-1] = center(fg(violet).Bold(true).Render("● FIND SOMETHING NEW WITH S"), width)
}
func sidePanelWidth(width int) int { return min(48, max(34, width/3)) }
func (m model) hero(width, height int) []string {
	if width <= 100 {
		if height < 10 {
			if m.picker != pickerClosed {
				return m.pickerContent(width, height)
			}
			return m.heroInfo(width, height)
		}
		playerHeight := max(6, height*2/3)
		main := m.heroInfo(width, playerHeight)
		if m.picker != pickerClosed {
			main = m.pickerContent(width, playerHeight)
		}
		return append(main, m.queuePanel(width, height-playerHeight)...)
	}
	sw, mw := sidePanelWidth(width), mainPaneWidth(width)
	main := m.heroInfo(mw, height)
	if m.picker != pickerClosed {
		main = m.pickerContent(mw, height)
	}
	side := m.queuePanel(sw, height)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = pad(main[i], mw) + "   " + pad(side[i], sw)
	}
	return lines
}

type panel struct {
	lines []string
	width int
	base  lipgloss.Style
}

func newPanel(width, height int) *panel {
	base := lipgloss.NewStyle().Background(panelBg)
	lines := make([]string, max(0, height))
	for i := range lines {
		lines[i] = base.Render(strings.Repeat(" ", max(0, width)))
	}
	return &panel{lines, width, base}
}
func (p *panel) put(row int, value string, style lipgloss.Style) {
	if row >= 0 && row < len(p.lines) {
		p.lines[row] = style.Render(pad(" "+clip(value, p.width-4), p.width))
	}
}
func (m model) queuePanel(width, height int) []string {
	panel := newPanel(width, height)
	plain := panel.base.Foreground(muted)
	trackStyle := panel.base.Foreground(trackFg).Bold(true)
	accent := panel.base.Foreground(amber).Bold(true)
	put := panel.put
	put(0, "› UP NEXT", accent)
	put(1, strings.Repeat("─", max(0, width-4)), plain)
	if m.queue.err != nil {
		put(3, "QUEUE UNAVAILABLE", trackStyle)
		put(5, spotifyMessage(m.queue.err), plain)
		put(height-2, "C RECONNECT SPOTIFY", accent)
	} else if m.queue.busy && len(m.queue.tracks) == 0 {
		put(3, m.loadingLabel("LOADING UPCOMING SONGS"), trackStyle)
	} else if len(m.queue.tracks) == 0 {
		put(3, "NOTHING IN THE QUEUE", trackStyle)
		put(5, "S SEARCH FOR A SONG", accent)
	} else if height < 14 {
		visible := min(len(m.queue.tracks), max(1, height-3))
		for i := 0; i < visible; i++ {
			put(2+i, fmt.Sprintf("%02d %s", i+1, clip(m.queue.tracks[i].Name, width-9)), trackStyle)
		}
	} else {
		visible := min(len(m.queue.tracks), max(1, (height-3)/2))
		for i := 0; i < visible; i++ {
			track := m.queue.tracks[i]
			put(2+i*2, fmt.Sprintf("%02d %s", i+1, clip(track.Name, width-9)), trackStyle)
			put(3+i*2, "   "+clip(track.Artist, width-8), plain)
		}
	}
	if height > 2 && m.queue.err == nil {
		put(height-1, "SPOTIFY QUEUE", plain)
	}
	return panel.lines
}
func (m model) homeLines(width, height int) []string {
	if width < 52 || height < 12 {
		return m.compactHomeLines(width, height)
	}
	lines := []string{m.header(width), rule(width)}
	lines = append(lines, m.hero(width, height-6)...)
	lines = append(lines, rule(width), m.timeline(width))
	controls := "SPACE PAUSE   ← PREV   → NEXT   S SEARCH   P PLAYLISTS   U URL   +/- VOL"
	if m.typing() {
		controls = "ENTER " + pickerLabels[m.picker].enter + "   ESC CLOSE"
		if m.picker != pickerLink {
			controls += "   TAB SONGS/PLAYLISTS"
		}
	} else if m.picker == pickerResults {
		controls = "↑/↓ CHOOSE   ENTER PLAY   S NEW SEARCH   ESC CLOSE"
		if m.resultKind == playlistResults {
			controls = "↑/↓ CHOOSE   ENTER OPEN   P RELOAD   ESC CLOSE"
		}
		if m.resultKind == playlistTrackResults {
			controls = "↑/↓ CHOOSE   ENTER PLAY   BACKSPACE PLAYLISTS   ESC CLOSE"
		}
	}
	other := "? HELP   , SETTINGS   Q QUIT"
	if width < 120 && m.picker == pickerClosed {
		controls = "SPACE PAUSE  ←/→ SKIP  S SEARCH  P LIST  U URL  +/- VOL"
		other = "? HELP  , SETTINGS"
		if width < 70 {
			controls = "SPACE PAUSE  S SEARCH  P LIST  U URL"
			other = "? HELP"
		}
	}
	if m.picker != pickerClosed {
		other = "LIVE PLAYER"
	}
	lines = append(lines, spread(fg(teal).Bold(true).Render(controls), fg(muted).Render(other), width), fg(muted).Render(" ● ")+fg(amber).Bold(true).Render(clip(m.feedback(), width-3)))
	return lines
}
func (m model) timeline(width int) string {
	status := m.displayStatus()
	elapsed, duration := timecode(status.PositionSeconds), timecode(status.DurationMS/1000)
	bw := width - ansi.StringWidth(elapsed) - ansi.StringWidth(duration) - 4
	if bw < 4 {
		return spread(elapsed, duration, width)
	}
	fraction := 0.0
	if status.DurationMS > 0 {
		fraction = min(1, max(0, status.PositionSeconds/(status.DurationMS/1000)))
	}
	bar := m.ui.progress
	bar.SetWidth(bw)
	return elapsed + "  " + bar.ViewAs(fraction) + "  " + duration
}
func (m model) compactHomeLines(width, height int) []string {
	lines := make([]string, max(0, height))
	copy(lines, []string{m.header(width), rule(width), fg(white).Bold(true).Render(clip(strings.ToUpper(m.trackName()), width)), fg(green).Render(clip(m.status.Artist, width)), fg(muted).Render(clip(m.status.Album, width))})
	if height > 5 {
		hints := "SPACE pause s search p playlists u URL"
		if width < 52 {
			hints = "s search u URL p playlists"
		}
		lines[height-3] = m.timeline(width)
		lines[height-2] = fg(teal).Render(clip(hints, width))
		lines[height-1] = fg(muted).Render(clip(m.feedback(), width))
	}
	return lines
}
func (m model) pickerContent(width, height int) []string {
	panel := newPanel(width, height)
	base := panel.base
	accent := base.Foreground(teal).Bold(true)
	subtle := base.Foreground(muted)
	trackStyle := base.Foreground(trackFg)
	selected := lipgloss.NewStyle().Background(cardBg).Foreground(white).Bold(true)
	selectedArtist := selected.Foreground(teal).Bold(false)
	put := panel.put
	labels := pickerLabels[m.picker]
	title := labels.title
	if m.picker == pickerResults {
		title = fmt.Sprintf("› FIND MUSIC / %d RESULTS", len(m.results))
		if m.resultKind == playlistResults {
			title = fmt.Sprintf("› MY PLAYLISTS / %d RESULTS", len(m.results))
			labels.footer = "↑/↓ CHOOSE   ENTER OPEN   P RELOAD"
		}
		if m.resultKind == playlistTrackResults {
			title = "› PLAYLIST / " + m.playlistName
			labels.footer = "↑/↓ CHOOSE   ENTER PLAY   BACKSPACE PLAYLISTS"
		}
	}
	put(0, title, accent)
	subtitle := labels.subtitle
	if m.picker == pickerResults {
		subtitle = "SEARCH / " + m.query
		if m.resultKind == playlistResults && m.query == "" {
			subtitle = "YOUR SPOTIFY LIBRARY"
		}
		if m.resultKind == playlistTrackResults {
			subtitle = fmt.Sprintf("%d TRACKS / SPOTIFY", len(m.results))
		}
	}
	put(1, subtitle, subtle)
	separator := lipgloss.NewStyle().Border(lipgloss.NormalBorder(), true, false, false, false).BorderForegroundBlend(amber, teal).Width(max(1, width-4)).Render("")
	put(2, strings.Split(separator, "\n")[0], subtle)
	if m.browsingPlaylists() && len(m.ui.playlists.Items()) > 0 {
		library := m.ui.playlists
		library.SetSize(max(1, width-4), max(1, height-4))
		for i, line := range strings.Split(library.View(), "\n") {
			if i+3 < height-1 {
				put(i+3, line, base)
			}
		}
		put(height-1, "↑/↓ CHOOSE  ENTER OPEN  / FILTER", subtle)
		return panel.lines
	}
	if m.typing() {
		put(4, m.input.View(), base)
		put(6, "ENTER "+labels.enter+"   ESC CLOSE", subtle)
		if m.picker == pickerPlaylists {
			put(8, "Leave empty to browse all your playlists.", accent)
			put(9, "TAB SWITCH TO SONG SEARCH", subtle)
		} else if height > 9 {
			put(8, "A Spotify track link works here too.", accent)
		}
	} else if m.searching {
		put(4, m.loadingLabel("Searching Spotify..."), accent)
		if m.resultKind == playlistResults {
			put(4, m.loadingLabel("Loading your playlists..."), accent)
		}
		if m.resultKind == playlistTrackResults {
			put(4, m.loadingLabel("Loading playlist tracks..."), accent)
		}
		put(6, "Finish sign in in your browser if prompted.", subtle)
	} else if m.errorText != "" {
		put(4, m.errorText, base.Foreground(amber))
	} else if len(m.results) == 0 {
		put(4, "No tracks found. Press S to try again.", subtle)
		if m.resultKind == playlistResults {
			put(4, "No playlists found. Press P to reload.", subtle)
		}
	} else {
		visible := min(len(m.results), max(1, (height-4)/2))
		start := min(max(0, m.selected-visible+1), len(m.results)-visible)
		for i := 0; i < visible && 3+2*i < height-1; i++ {
			track := m.results[start+i]
			name := fmt.Sprintf("%02d %s", start+i+1, track.Name)
			if start+i == m.selected {
				put(3+2*i, "› "+name, selected)
				put(4+2*i, "    "+track.Artist, selectedArtist)
			} else {
				put(3+2*i, "  "+name, trackStyle)
				put(4+2*i, "    "+track.Artist, subtle)
			}
		}
	}
	if height > 3 {
		put(height-1, labels.footer, subtle)
	}
	return panel.lines
}
func (m model) pickerLines(width, height int) []string {
	lines := []string{m.header(width), fg(muted).Render(clip("NOW PLAYING / "+m.trackName(), width)), rule(width)}
	lines = append(lines, m.pickerContent(width, max(0, height-4))...)
	return append(lines, fg(green).Render(clip("● "+m.feedback(), width)))
}
func fitScreen(content string, width, height int) string {
	lines := strings.Split(content, "\n")
	lines = lines[:min(len(lines), max(1, height))]
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], max(1, width), "")
	}
	return strings.Join(lines, "\n")
}
func (m model) render() string {
	width, height := max(1, m.width), max(1, m.height)
	if m.ui.form != nil {
		title := "MUZE / SETTINGS · AYU DARK"
		if m.ui.formKind == "clientID" {
			title = "MUZE / CONNECT SPOTIFY"
		}
		return modal(fg(amber).Bold(true).Render(title)+"\n\n"+m.ui.form.View()+"\n\n"+fg(muted).Render("Esc back · Ctrl+C quit"), width, height)
	}
	if m.ui.showHelp {
		return modal(m.helpContent(max(1, min(70, width-8))), width, height)
	}
	if m.authScreen {
		content := m.authContent(max(1, min(70, width-6)))
		if width >= 60 && height >= 26 {
			return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center,
				lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForegroundBlend(amber, teal).Padding(1, 2).Background(deep).Render(content),
				lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(deep)))
		}
		return fitScreen(content, width, height)
	}
	if width < 30 || height < 10 {
		return fitScreen(strings.Join([]string{"● MUZE " + strings.ToUpper(m.status.State), m.trackName(), m.status.Artist, "s search u URL space pause q quit"}, "\n"), width, height)
	}
	inner := m.layout()
	var lines []string
	if m.picker != pickerClosed && (inner.width < 52 || inner.height < 12) {
		lines = m.pickerLines(inner.width, inner.height)
	} else {
		lines = m.homeLines(inner.width, inner.height)
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, frame(lines, min(width-2, 200), height-2), lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(deep)))
}
func (m model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.WindowTitle = "muze"
	return view
}
