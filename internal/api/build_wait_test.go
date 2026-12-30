package api

import (
	"testing"
	"time"
)

func TestBuildDeadline(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }

	type poll struct {
		minute  int
		status  string
		attempt int
	}
	tests := []struct {
		name      string
		polls     []poll
		want      time.Time
		restarted bool
	}{
		{name: "older API without attempts", polls: []poll{{1, "building", 0}, {10, "building", 0}}, want: at(15)},
		{name: "one run", polls: []poll{{0, "building", 1}, {10, "building", 1}}, want: at(15)},
		{name: "queue time does not count", polls: []poll{{0, "queued", 0}, {9, "queued", 0}, {10, "building", 1}}, want: at(25)},
		{name: "restart gives a full run", polls: []poll{{0, "building", 1}, {14, "building", 2}}, want: at(29), restarted: true},
		{name: "whole wait is bounded", polls: []poll{{0, "building", 1}, {14, "building", 2}, {28, "building", 3}, {40, "building", 4}}, want: at(45), restarted: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deadline := newBuildDeadline(start)
			var restarted bool
			for _, p := range tt.polls {
				restarted = deadline.observe(at(p.minute), p.status, p.attempt) || restarted
			}
			if !deadline.at.Equal(tt.want) {
				t.Errorf("deadline = %v, want %v", deadline.at.Sub(start), tt.want.Sub(start))
			}
			if restarted != tt.restarted {
				t.Errorf("restarted = %v, want %v", restarted, tt.restarted)
			}
		})
	}
}
