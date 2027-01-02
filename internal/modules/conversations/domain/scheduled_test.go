package domain

import (
	"errors"
	"testing"
	"time"
)

func TestScheduleInputValidate(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	ok := ScheduleInput{Body: "¿Pudiste verlo?", SendAt: now.Add(time.Hour)}
	if err := ok.Validate(now); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]ScheduleInput{
		"empty":      {Body: " ", SendAt: now.Add(time.Hour)},
		"too soon":   {Body: "x", SendAt: now.Add(30 * time.Second)},
		"past":       {Body: "x", SendAt: now.Add(-time.Hour)},
		"too far":    {Body: "x", SendAt: now.Add(MaxScheduleAhead + time.Minute)},
		"bad format": {Body: "x", Format: "html", SendAt: now.Add(time.Hour)},
	} {
		if err := in.Validate(now); !errors.Is(err, ErrInvalidSchedule) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
