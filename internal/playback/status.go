package playback

type Status struct {
	State           string
	Title           string
	Artist          string
	Album           string
	URL             string
	DurationMS      float64
	PositionSeconds float64
	Volume          int
}
type Action string

const (
	PlayPause     Action = "playpause"
	NextTrack     Action = "next"
	PreviousTrack Action = "previous"
	VolumeUp      Action = "volume-up"
	VolumeDown    Action = "volume-down"
	SelectTrack   Action = "select-track"
)

func hasChanged(before, after Status, kind Action) bool {
	switch kind {
	case PlayPause:
		return before.State != after.State
	case NextTrack, PreviousTrack:
		return after.URL != "" && before.URL != after.URL
	case VolumeUp, VolumeDown:
		return before.Volume != after.Volume
	}
	return false
}
