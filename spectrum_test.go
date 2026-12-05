package main

import (
	"strings"
	"testing"
)

func TestParseSpectrumFrame(t *testing.T) {
	frame := strings.Repeat("500;", spectrumBands)
	values, ok := parseSpectrumFrame(frame)
	if !ok || values[0] != 0.5 || values[spectrumBands-1] != 0.5 {
		t.Fatal("valid CAVA frame was not decoded")
	}
	for _, invalid := range []string{"", "1;2;", strings.Repeat("1001;", spectrumBands), strings.Repeat("bad;", spectrumBands)} {
		if _, ok := parseSpectrumFrame(invalid); ok {
			t.Errorf("accepted invalid frame %q", invalid)
		}
	}
}
