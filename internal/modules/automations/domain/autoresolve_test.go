package domain

import (
	"errors"
	"testing"
)

func TestAutoRepliesAutoResolve(t *testing.T) {
	zone := func(string) error { return nil }

	got, err := AutoReplies{AutoResolveHours: 48, AutoResolveMessage: "Cerramos  \n", AutoResolveWaiting: true}.Normalize(zone)
	if err != nil || got.AutoResolveHours != 48 || got.AutoResolveMessage != "Cerramos" || !got.AutoResolveWaiting {
		t.Fatalf("kept: %+v %v", got, err)
	}

	// Off: the message and the choice are not kept.
	got, err = AutoReplies{AutoResolveMessage: "x", AutoResolveWaiting: true}.Normalize(zone)
	if err != nil || got.AutoResolveMessage != "" || got.AutoResolveWaiting {
		t.Fatalf("off: %+v %v", got, err)
	}

	for _, h := range []int{-1, MaxAutoResolveHours + 1} {
		_, err := AutoReplies{AutoResolveHours: h}.Normalize(zone)
		var v *ValidationError
		if !errors.As(err, &v) || v.Fields[0].Field != "auto_resolve_hours" {
			t.Fatalf("%d: %v", h, err)
		}
	}
}
