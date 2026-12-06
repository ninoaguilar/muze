package spotify

import (
	"errors"
	"net/url"
	"strings"
)

func ValidID(id string) bool {
	if len(id) != 22 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
func LooksLikeTrackLink(value string) bool {
	return strings.HasPrefix(value, "spotify:") || strings.Contains(value, "spotify.com/")
}
func ParseTrackURI(input string) (string, error) {
	value := strings.TrimSpace(input)
	if id, ok := strings.CutPrefix(value, "spotify:track:"); ok {
		if ValidID(id) {
			return "spotify:track:" + id, nil
		}
		return "", errors.New("invalid Spotify track URI")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() != "open.spotify.com" {
		return "", errors.New("paste a Spotify track link or spotify:track: URI")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 3 && strings.HasPrefix(parts[0], "intl-") {
		parts = parts[1:]
	}
	if len(parts) != 2 || parts[0] != "track" || !ValidID(parts[1]) {
		return "", errors.New("the link must point to a Spotify track")
	}
	return "spotify:track:" + parts[1], nil
}
