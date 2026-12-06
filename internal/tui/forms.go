package tui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"muze/internal/spotify/webapi"
)

type preferences struct {
	Effect        string `json:"effect"`
	ReducedMotion bool   `json:"reduced_motion"`
}
type settingsDraft struct {
	Preferences preferences
	Account     string
}
type settingsSavedMsg struct {
	prefs   preferences
	account string
	err     error
}

func loadPreferences() preferences {
	p := preferences{Effect: "equalizer"}
	dir, err := webapi.ConfigDir()
	if err != nil {
		return p
	}
	if data, err := os.ReadFile(filepath.Join(dir, "preferences.json")); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	if p.Effect != "equalizer" && p.Effect != "pulse" && p.Effect != "off" {
		p.Effect = "equalizer"
	}
	return p
}
func savePreferences(p preferences) error {
	dir, err := webapi.ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".preferences-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "preferences.json"))
}

func ayuFormTheme(_ bool) *huh.Styles {
	t := huh.ThemeBase(true)
	for _, f := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
		f.Base = f.Base.Foreground(white).BorderForeground(amber)
		f.Title = fg(amber).Bold(true)
		f.Description = fg(muted)
		f.ErrorIndicator = f.ErrorIndicator.Foreground(lipgloss.Color("#F07178"))
		f.ErrorMessage = f.ErrorMessage.Foreground(lipgloss.Color("#F07178"))
		f.Option = fg(white)
		f.SelectedOption = fg(green)
		f.SelectSelector = f.SelectSelector.Foreground(teal)
		f.NextIndicator = f.NextIndicator.Foreground(amber)
		f.PrevIndicator = f.PrevIndicator.Foreground(amber)
		f.TextInput.Text = fg(white)
		f.TextInput.Prompt = fg(teal)
		f.TextInput.Placeholder = fg(muted)
		f.TextInput.Cursor = fg(green)
		f.FocusedButton = f.FocusedButton.Foreground(deep).Background(amber)
		f.BlurredButton = f.BlurredButton.Foreground(white).Background(cardBg)
		f.Next = f.FocusedButton
	}
	t.Help.ShortKey = fg(teal)
	t.Help.FullKey = fg(teal)
	t.Help.ShortDesc = fg(muted)
	t.Help.FullDesc = fg(muted)
	t.Group.Title = fg(amber).Bold(true)
	t.Group.Description = fg(muted)
	return t
}

func (m *model) prepareForm(form *huh.Form, kind string) tea.Cmd {
	m.ui.form = form.WithTheme(huh.ThemeFunc(ayuFormTheme))
	m.resizeForm()
	m.ui.formKind = kind
	return m.ui.form.Init()
}

func (m *model) resizeForm() {
	width, height := modalSize(m.width, m.height)
	m.ui.form.WithWidth(max(8, width-2)).WithHeight(max(4, height-3))
}

func (m model) formContent(width, height int) string {
	title := "MUZE / SETTINGS"
	if m.ui.formKind == "clientID" {
		title = "MUZE / CONNECT SPOTIFY"
	}
	content := m.ui.form.View()
	_, limit := modalSize(width, height)
	if limit < 13 {
		field := m.ui.form.GetFocusedField()
		content = field.View()
		if err := field.Error(); err != nil {
			content += "\n" + fg(amber).Render(err.Error())
		}
	}
	lines := []string{fg(amber).Bold(true).Render(title), content}
	if m.ui.formKind == "clientID" {
		if limit >= 9 {
			lines = append(lines, fg(muted).Render("Spotify app redirect URI"))
		}
		lines = append(lines, fg(muted).Render(webapi.RedirectURL))
	}
	hint := "Enter next  Esc back"
	if m.ui.formKind == "clientID" {
		hint = "Enter sign in  Esc back"
	}
	lines = append(lines, fg(teal).Render(hint))
	return strings.Join(lines, "\n")
}

func (m *model) clientIDForm() tea.Cmd {
	value := ""
	m.ui.clientID = &value
	m.authClientID = true
	return m.prepareForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().Key("client_id").Title("Paste your Spotify Client ID").Value(m.ui.clientID).
			Validate(func(value string) error {
				if !validClientID(strings.TrimSpace(value)) {
					return errors.New("Use the 32-character Client ID from Spotify app settings.")
				}
				return nil
			}),
	)), "clientID")
}

func (m *model) openSettings() tea.Cmd {
	m.ui.draft = &settingsDraft{Preferences: m.ui.prefs, Account: "keep"}
	return m.prepareForm(huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().Title("Playing effect").Options(
				huh.NewOption("Equalizer", "equalizer"), huh.NewOption("Pulse", "pulse"), huh.NewOption("Off", "off"),
			).Value(&m.ui.draft.Preferences.Effect),
		),
		huh.NewGroup(huh.NewConfirm().Title("Reduce motion?").Affirmative("Yes").Negative("No").Value(&m.ui.draft.Preferences.ReducedMotion)),
		huh.NewGroup(huh.NewSelect[string]().Title("Spotify account").Options(
			huh.NewOption("Keep current connection", "keep"), huh.NewOption("Reconnect Spotify", "reconnect"), huh.NewOption("Change app client ID", "clientID"),
		).Value(&m.ui.draft.Account)),
	), "settings")
}

func (m model) updateForm(message tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := message.(tea.KeyPressMsg); ok && msg.String() == "esc" {
		m.ui.form = nil
		m.authClientID = false
		return m, nil
	}
	_, cmd := m.ui.form.Update(message)
	switch m.ui.form.State {
	case huh.StateAborted:
		m.ui.form = nil
		m.authClientID = false
		return m, nil
	case huh.StateCompleted:
		kind := m.ui.formKind
		m.ui.form = nil
		if kind == "clientID" {
			clientID := strings.TrimSpace(*m.ui.clientID)
			m.authClientID = false
			m.authorizing = true
			m.errorText = ""
			return m, func() tea.Msg {
				if err := webapi.SaveClientID(clientID); err != nil {
					return authMsg{err: err}
				}
				return authMsg{err: webapi.Connect(context.Background())}
			}
		}
		draft := *m.ui.draft
		return m, func() tea.Msg {
			return settingsSavedMsg{prefs: draft.Preferences, account: draft.Account, err: savePreferences(draft.Preferences)}
		}
	}
	return m, cmd
}
