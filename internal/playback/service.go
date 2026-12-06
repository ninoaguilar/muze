package playback

import (
	"context"
	"fmt"
	"time"
)

// Device sends desktop commands and reads the player's current status.
type Device interface {
	Status(context.Context) (Status, error)
	Send(context.Context, Action) error
	SendTrack(context.Context, string) (string, error)
}

type Service struct {
	device Device
}

func NewService(device Device) *Service {
	return &Service{device: device}
}

// VerificationError means the command was sent but the resulting status could not be read.
type VerificationError struct {
	Err error
}

func (e *VerificationError) Error() string {
	return fmt.Sprintf("could not verify playback: %v", e.Err)
}

func (e *VerificationError) Unwrap() error { return e.Err }

func (s *Service) Status() (Status, error) {
	return s.device.Status(context.Background())
}

func (s *Service) Perform(kind Action, before Status) (Status, bool, error) {
	if err := s.device.Send(context.Background(), kind); err != nil {
		return before, false, err
	}
	return s.observe(before, 2500*time.Millisecond, func(after Status) bool {
		return hasChanged(before, after, kind)
	})
}

func (s *Service) Play(uri string, before Status) (Status, bool, error) {
	validated, err := s.device.SendTrack(context.Background(), uri)
	if err != nil {
		return before, false, err
	}
	return s.observe(before, 3*time.Second, func(after Status) bool {
		return after.URL == validated && after.State == "playing" &&
			(before.URL != validated || before.State != "playing" ||
				after.PositionSeconds < before.PositionSeconds-0.5 || before.PositionSeconds < 2)
	})
}

func (s *Service) observe(before Status, timeout time.Duration, changed func(Status) bool) (Status, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	last := before
	observed := false
	for {
		status, err := s.device.Status(ctx)
		if err != nil {
			if ctx.Err() != nil && observed {
				return last, false, nil
			}
			return last, false, &VerificationError{Err: err}
		}
		if changed(status) {
			return status, true, nil
		}
		last = status
		observed = true
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return last, false, nil
		case <-timer.C:
		}
	}
}
