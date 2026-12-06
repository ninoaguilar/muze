package tui

import tea "charm.land/bubbletea/v2"

func Run(p player) error {
	app := newModel(p)
	app.ui.audio = &audioSpectrum{}
	defer app.ui.audio.close()
	_, err := tea.NewProgram(app).Run()
	return err
}
