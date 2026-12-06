package playback

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeDevice struct {
	sendErr error
	read    func(context.Context) (Status, error)
	sent    Action
}

func (d *fakeDevice) Send(_ context.Context, action Action) error {
	d.sent = action
	return d.sendErr
}

func (*fakeDevice) SendTrack(_ context.Context, uri string) (string, error) {
	return uri, nil
}

func (d *fakeDevice) Status(ctx context.Context) (Status, error) {
	return d.read(ctx)
}

func TestPerform(t *testing.T) {
	failure := errors.New("device unavailable")
	before := Status{State: "playing"}
	after := Status{State: "paused"}
	for _, tt := range []struct {
		name         string
		sendErr      error
		read         func(context.Context) (Status, error)
		want         Status
		changed      bool
		verification bool
	}{
		{name: "command fails", sendErr: failure, want: before},
		{name: "change observed", read: func(context.Context) (Status, error) { return after, nil }, want: after, changed: true},
		{name: "verification fails", read: func(context.Context) (Status, error) { return Status{}, failure }, want: before, verification: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			device := &fakeDevice{sendErr: tt.sendErr, read: tt.read}
			got, changed, err := NewService(device).Perform(PlayPause, before)
			var verification *VerificationError
			if got != tt.want || changed != tt.changed || device.sent != PlayPause ||
				errors.As(err, &verification) != tt.verification ||
				(errors.Is(err, failure) != (tt.sendErr != nil || tt.verification)) {
				t.Fatalf("status = %+v, changed = %t, error = %v, action = %s", got, changed, err, device.sent)
			}
		})
	}
}

func TestObserveDeadline(t *testing.T) {
	before := Status{State: "playing"}
	for _, observed := range []bool{false, true} {
		device := &fakeDevice{read: func(ctx context.Context) (Status, error) {
			if observed {
				return before, nil
			}
			<-ctx.Done()
			return Status{}, ctx.Err()
		}}
		got, changed, err := NewService(device).observe(before, time.Millisecond, func(Status) bool { return false })
		if got != before || changed || errors.Is(err, context.DeadlineExceeded) == observed {
			t.Fatalf("observed = %t, status = %+v, changed = %t, error = %v", observed, got, changed, err)
		}
	}
}
