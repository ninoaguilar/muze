package tui

import (
	"errors"
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"muze/internal/spotify/webapi"
)

type layout struct{ width, height int }

func (m model) layout() layout    { return layout{min(m.width-2, 200) - 2, m.height - 4} }
func mainPaneWidth(width int) int { return width - sidePanelWidth(width) - 3 }

// Reserve enough columns for both pane contents before splitting the view.
func splitPanes(width, height int) bool {
	return height >= 8 && mainPaneWidth(width) >= 62
}

func (m model) pickerSize() layout {
	inner := m.layout()
	if m.width < 30 || m.height < 10 {
		return layout{m.width, m.height}
	}
	if inner.width < 52 || inner.height < 12 {
		return inner
	}
	height := inner.height - 6
	if splitPanes(inner.width, height) {
		return layout{mainPaneWidth(inner.width), height}
	}
	return layout{inner.width, height - 1}
}

func (m model) inputWidth() int {
	return max(1, m.pickerSize().width-10)
}

var (
	green    = lipgloss.Color("#AAD94C")
	white    = lipgloss.Color("#E6E1CF")
	muted    = lipgloss.Color("#9AA6B2")
	softGray = lipgloss.Color("#2D3640")
	amber    = lipgloss.Color("#E6B450")
	teal     = lipgloss.Color("#95E6CB")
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
	if m.ui.audio != nil {
		_, err := m.ui.audio.snapshot()
		if err != nil {
			return "Visualizer: " + err.Error()
		}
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
	lines[0] = center(fg(teal).Bold(true).Render("NOW PLAYING")+subtle.Render(" / SPOTIFY DESKTOP"), width)
	if m.width >= 100 && m.height >= 23 {
		m.drawPlayingEffect(lines, width)
	}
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
			lines[start+6] = center(fg(amber).Bold(true).Render(clip(m.status.Artist, width)), width)
			lines[start+7] = center(subtle.Render(clip(m.status.Album, width)), width)
			return lines
		}
	}
	card := lipgloss.NewStyle().Background(cardBg)
	if height > 0 && height <= 5 {
		for i, value := range []string{m.trackName(), m.status.Artist, m.status.Album} {
			if i+1 < height {
				lines[i+1] = center(fg(white).Render(clip(value, width)), width)
			}
		}
	}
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
	return lines
}
func (m model) transport(width int) string {
	play := "SPACE ▶ PLAY"
	if m.status.State == "playing" {
		play = "SPACE Ⅱ PAUSE"
	}
	volume := fmt.Sprintf("VOL %d%%", m.status.Volume)
	if width < 45 {
		return spread(fg(green).Bold(true).Render(play), fg(muted).Render("←/→ "+volume), width)
	}
	return spread(fg(green).Bold(true).Render(play)+"  ← PREV  → NEXT", fg(muted).Render(volume), width)
}

func sidePanelWidth(width int) int { return min(48, max(30, width/3)) }

func (m model) queuePreview(width int) string {
	status := "Queue empty"
	switch {
	case m.queue.err != nil:
		status = "Unavailable"
		if errors.Is(m.queue.err, webapi.ErrNotConnected) || errors.Is(m.queue.err, webapi.ErrReconnect) {
			status = "Press C to connect"
		}
	case len(m.queue.tracks) > 0:
		status = m.queue.tracks[0].Name
	case m.queue.busy || !m.loaded:
		status = m.loadingLabel("Loading…")
	}
	return clip(fg(amber).Bold(true).Render("UP NEXT  ")+fg(white).Render(status), width)
}

// Keep the single-column player consistent as the terminal grows taller.
func (m model) compactHeroInfo(width, height int) []string {
	lines := make([]string, max(0, height))
	if height == 0 {
		return lines
	}
	if height >= 10 && width >= 58 {
		if title, _ := displayHeadline(m.trackName(), width-2); title != nil {
			return m.heroInfo(width, height)
		}
	}
	lines[0] = center(fg(teal).Bold(true).Render("NOW PLAYING")+fg(muted).Render(" / SPOTIFY DESKTOP"), width)
	for i, value := range []string{m.trackName(), m.status.Artist, m.status.Album} {
		if i+1 < height {
			lines[i+1] = center(fg(white).Render(clip(value, width)), width)
		}
	}
	if m.width >= 100 && m.height >= 23 {
		m.drawPlayingEffect(lines, width)
	}
	return lines
}

func (m model) hero(width, height int) []string {
	if !splitPanes(width, height) {
		if m.picker != pickerClosed {
			return append(m.pickerContent(width, height-1), m.queuePreview(width))
		}
		return append(m.compactHeroInfo(width, height-1), m.queuePreview(width))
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
	trackStyle := panel.base.Foreground(trackFg)
	accent := panel.base.Foreground(teal).Bold(true)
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
	transport := m.transport(width)
	if m.typing() || m.browsingPlaylists() && m.ui.playlists.SettingFilter() {
		transport = fg(muted).Render(clip("NOW PLAYING  "+m.trackName(), width))
	}
	lines = append(lines, transport, m.timeline(width))
	hints := "S SEARCH  P PLAYLISTS  U URL"
	if width >= 80 {
		hints += "  +/- VOL"
	}
	if m.picker != pickerClosed {
		hints = m.pickerHint(width - 7)
	}
	other := "? HELP"
	if m.typing() {
		other = ""
		if m.picker != pickerLink && width >= 60 {
			other = "TAB SWITCH SEARCH"
		}
	} else if m.browsingPlaylists() && m.ui.playlists.SettingFilter() {
		other = ""
	} else if width >= 74 && m.picker == pickerClosed {
		other += "  , SETTINGS"
	}
	lines = append(lines, spread(fg(teal).Bold(true).Render(hints), fg(muted).Render(other), width),
		fg(muted).Render(" ● ")+fg(amber).Render(clip(m.feedback(), width-3)))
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
	lines := []string{
		m.header(width),
		fg(white).Bold(true).Render(clip(m.trackName(), width)),
		fg(green).Render(clip(m.status.Artist, width)),
		m.transport(width),
		m.timeline(width),
		fg(teal).Render(clip("s search p list u URL ? help", width)),
	}
	if m.errorText != "" || m.statusErr != nil {
		lines = append(lines, fg(amber).Render(clip(m.feedback(), width)))
	}
	if height >= 8 {
		lines = append(lines, m.queuePreview(width))
	}
	return lines
}

func (m model) pickerHint(width int) string {
	if m.typing() {
		return "ENTER " + pickerLabels[m.picker].enter + "  ESC BACK"
	}
	if width < 34 {
		if m.resultKind == playlistResults && m.ui.playlists.SettingFilter() {
			return "ENTER APPLY  ESC BACK"
		}
		if m.resultKind == playlistResults {
			return "↑↓  ENTER OPEN  / FILTER"
		}
		return "↑↓  ENTER PLAY  ESC BACK"
	}
	switch m.resultKind {
	case playlistResults:
		if m.ui.playlists.SettingFilter() {
			return "ENTER APPLY  ESC BACK"
		}
		return "↑↓ MOVE  ENTER OPEN  / FILTER"
	default:
		return "↑↓ MOVE  ENTER PLAY  ESC BACK"
	}
}

func (m model) pickerContent(width, height int) []string {
	panel := newPanel(width, height)
	if height == 0 {
		return panel.lines
	}
	base := panel.base
	accent := base.Foreground(teal).Bold(true)
	subtle := base.Foreground(muted)
	selected := base.Background(cardBg).Foreground(white).Bold(true)
	put := panel.put

	title := pickerLabels[m.picker].title
	if m.picker == pickerResults {
		switch m.resultKind {
		case playlistResults:
			title = "› MY PLAYLISTS"
		case playlistTrackResults:
			title = "› " + m.playlistName
		default:
			title = fmt.Sprintf("› FIND MUSIC / %d RESULTS", len(m.results))
		}
	}
	put(0, title, accent)
	firstRow := 1
	if height >= 8 && !m.typing() {
		if m.resultKind == trackResults && m.query != "" {
			put(1, m.query, subtle)
			firstRow++
		}
	}
	switch {
	case m.typing():
		put(firstRow, m.input.View(), base)
		if m.errorText != "" {
			put(firstRow+1, m.errorText, base.Foreground(amber))
		}
	case m.searching:
		message := "Searching Spotify…"
		switch m.resultKind {
		case playlistResults:
			message = "Loading your playlists…"
		case playlistTrackResults:
			message = "Loading playlist tracks…"
		}
		put(firstRow, m.loadingLabel(message), accent)
	case m.errorText != "":
		for i, line := range strings.Split(lipgloss.Wrap(m.errorText, max(1, width-4), ""), "\n") {
			put(firstRow+i, line, base.Foreground(amber))
		}
	case m.browsingPlaylists() && len(m.ui.playlists.Items()) > 0:
		library := m.ui.playlists
		if height < 7 {
			if library.SettingFilter() {
				put(firstRow, library.FilterInput.View(), base)
				firstRow++
			}
			if item, ok := library.SelectedItem().(playlistItem); ok {
				put(firstRow, "› "+item.track.Name, selected)
			} else {
				put(firstRow, "No matching playlists", subtle)
			}
		} else {
			for i, line := range strings.Split(library.View(), "\n") {
				put(firstRow+i, line, base)
			}
		}
	case len(m.results) == 0:
		label := "No tracks found. Press S to search."
		if m.resultKind == playlistResults {
			label = "No playlists. Press P to reload."
		}
		put(firstRow, label, subtle)
	default:
		rowCount := 1
		if height >= 8 {
			rowCount = 2
		}
		visible := max(1, (height-firstRow)/rowCount)
		start := min(max(0, m.selected-visible+1), max(0, len(m.results)-visible))
		for i := start; i < min(len(m.results), start+visible); i++ {
			item := m.results[i]
			row := firstRow + (i-start)*rowCount
			style, marker := base.Foreground(trackFg), "  "
			if i == m.selected {
				style, marker = selected, "› "
			}
			put(row, marker+item.Name, style)
			if rowCount == 2 {
				put(row+1, "  "+item.Artist, subtle)
			}
		}
	}
	if height == 1 && m.typing() {
		put(0, m.input.View(), base)
	}
	return panel.lines
}

func (m model) pickerLines(width, height int) []string {
	body := m.pickerContent(width, max(0, height-1))
	return append(body, fg(teal).Render(clip(m.pickerHint(width), width)))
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
		return modal(m.formContent(width, height), width, height)
	}
	if m.ui.showHelp {
		return modal(m.helpContent(), width, height)
	}
	if m.authScreen {
		inner, _ := modalSize(width, height)
		return modal(m.authContent(inner), width, height)
	}
	if width < 30 || height < 10 {
		lines := m.compactHomeLines(width, height)
		if m.picker != pickerClosed {
			lines = m.pickerLines(width, height)
		}
		return fitScreen(strings.Join(lines, "\n"), width, height)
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
	view.BackgroundColor = deep
	view.WindowTitle = "muze"
	return view
}
