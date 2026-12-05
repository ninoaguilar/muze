package main

import (
	"context"
	"errors"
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

func TestSpectrumPermissionErrorAndCancelledCapture(t *testing.T) {
	err := spectrumError("ERROR: AudioTap permissions missing! requesting...\nPlease add ghostty")
	if !strings.Contains(err.Error(), "allow system audio recording") {
		t.Fatalf("permission error was not explained: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &audioSpectrum{started: true, cancel: cancel}
	s.stop()
	s.fail(ctx, errors.New("stale failure"))
	if _, err := s.snapshot(); err != nil {
		t.Fatalf("stopped capture overwrote current state: %v", err)
	}
}
