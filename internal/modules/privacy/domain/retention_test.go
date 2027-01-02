package domain

import (
	"errors"
	"testing"
)

func TestRetentionNormalize(t *testing.T) {
	r, err := Retention{ConversationDays: 365, FileDays: 30, KeepTag: "  Legal "}.Normalize()
	if err != nil || r.KeepTag != "legal" || !r.On() {
		t.Fatalf("%+v %v", r, err)
	}
	if off, _ := (Retention{}).Normalize(); off.On() {
		t.Fatal("zero days is off")
	}
	for _, bad := range []Retention{{ConversationDays: 29}, {ConversationDays: 3651}, {FileDays: 6}} {
		if _, err := bad.Normalize(); !errors.Is(err, ErrRetentionRange) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := (Retention{KeepTag: "una etiqueta demasiado larga para guardar"}).Normalize(); !errors.Is(err, ErrKeepTag) {
		t.Error(err)
	}
}
