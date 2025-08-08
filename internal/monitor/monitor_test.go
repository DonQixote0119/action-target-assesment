package monitor

import (
	"testing"
	"time"
)

func TestLoss(t *testing.T) {
	cases := []struct {
		sent, recv int64
		want       float64
	}{
		{0, 0, 0},
		{10, 10, 0},
		{10, 9, 10},
		{10, 0, 100},
	}
	for _, c := range cases {
		got := loss(c.sent, c.recv)
		if (got-c.want) > 0.0001 || (c.want-got) > 0.0001 {
			t.Fatalf("loss(%d,%d)=%f want %f", c.sent, c.recv, got, c.want)
		}
	}
}

func TestMonitorSubscribeBroadcast(t *testing.T) {
	m := NewMonitor([]string{"example.com"}, 0, 0, 10, 0, 0)
	ch, cancel := m.Subscribe()
	defer cancel()

	select {
	case snap := <-ch:
		if _, ok := snap["example.com"]; !ok {
			t.Fatalf("expected example.com in snapshot")
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("timeout waiting for initial snapshot")
	}

	// Trigger a broadcast path via failure update
	m.updateFailure("example.com")

	select {
	case <-ch:
		// ok received an update
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("timeout waiting for broadcast")
	}
}
