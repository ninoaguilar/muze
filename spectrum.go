package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

const spectrumBands = 48

// audioSpectrum owns a CAVA child process and exposes its latest complete frame.
type audioSpectrum struct {
	mu      sync.Mutex
	values  [spectrumBands]float64
	err     error
	started bool
	cancel  context.CancelFunc
}

func (s *audioSpectrum) start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.err = nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()
	go s.capture(ctx)
}

func (s *audioSpectrum) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *audioSpectrum) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.started = false
		s.values = [spectrumBands]float64{}
	}
}

func (s *audioSpectrum) snapshot() ([spectrumBands]float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values, s.err
}

func (s *audioSpectrum) capture(ctx context.Context) {
	file, err := os.CreateTemp("", "muze-cava-*.conf")
	if err != nil {
		s.fail(err)
		return
	}
	defer os.Remove(file.Name())
	config := "[general]\nframerate = 25\nbars = 48\n[input]\nmethod = coreaudio\nsource = tap\n[output]\nmethod = raw\nraw_target = /dev/stdout\ndata_format = ascii\nascii_max_range = 1000\nchannels = mono\n"
	if _, err = io.WriteString(file, config); err != nil {
		file.Close()
		s.fail(err)
		return
	}
	if err = file.Close(); err != nil {
		s.fail(err)
		return
	}
	cmd := exec.CommandContext(ctx, "cava", "-p", file.Name())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.fail(err)
		return
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		s.fail(fmt.Errorf("start CAVA: %w", err))
		return
	}
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}
		line := scanner.Text()
		if strings.Contains(strings.ToLower(line), "permissions missing") {
			s.fail(fmt.Errorf("allow system audio recording for your terminal in macOS settings"))
		}
		if values, ok := parseSpectrumFrame(line); ok {
			s.mu.Lock()
			s.values = values
			s.err = nil
			s.mu.Unlock()
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return
	}
	if scanErr != nil {
		s.fail(scanErr)
		return
	}
	if waitErr != nil {
		_, previousErr := s.snapshot()
		if previousErr == nil {
			detail := strings.TrimSpace(stderr.String())
			if detail == "" {
				detail = waitErr.Error()
			}
			s.fail(fmt.Errorf("audio capture: %s", detail))
		}
		return
	}
	s.fail(fmt.Errorf("audio capture stopped"))
}

func (s *audioSpectrum) fail(err error) { s.mu.Lock(); defer s.mu.Unlock(); s.err = err }

func parseSpectrumFrame(frame string) ([spectrumBands]float64, bool) {
	var values [spectrumBands]float64
	parts := strings.Split(strings.TrimSuffix(frame, ";"), ";")
	if len(parts) != spectrumBands {
		return values, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 || n > 1000 {
			return values, false
		}
		values[i] = float64(n) / 1000
	}
	return values, true
}
