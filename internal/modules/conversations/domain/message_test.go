package domain_test

import (
	"strings"
	"testing"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestDeliveryNeverGoesBack(t *testing.T) {
	order := []domain.Delivery{domain.DeliveryPending, domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead}
	for i, from := range order {
		for j, to := range order {
			if to == domain.DeliveryPending {
				continue
			}
			if got, want := from.CanAdvance(to), j > i; got != want {
				t.Errorf("%s -> %s = %v, want %v", from, to, got, want)
			}
		}
	}
}

func TestFailedOnlyBeforeConfirmation(t *testing.T) {
	for _, from := range []domain.Delivery{domain.DeliveryPending, domain.DeliveryUnknown} {
		if !from.CanAdvance(domain.DeliveryFailed) {
			t.Errorf("%s should fail", from)
		}
	}
	for _, from := range []domain.Delivery{domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead, domain.DeliveryFailed} {
		if from.CanAdvance(domain.DeliveryFailed) {
			t.Errorf("%s must not become failed", from)
		}
	}
	if domain.DeliveryFailed.CanAdvance(domain.DeliverySent) {
		t.Error("a failed message must not become sent")
	}
}

func TestValidateBody(t *testing.T) {
	for body, ok := range map[string]bool{"hi": true, "": false, "   \n": false, strings.Repeat("a", 20000): true, strings.Repeat("a", 20001): false} {
		if got := domain.ValidateBody(body) == nil; got != ok {
			t.Errorf("len %d: ok=%v want %v", len(body), got, ok)
		}
	}
	if domain.ValidateClientID("") == nil || domain.ValidateClientID(strings.Repeat("x", 101)) == nil || domain.ValidateClientID("c-1") != nil {
		t.Error("client id validation")
	}
}
