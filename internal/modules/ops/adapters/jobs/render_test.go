package jobs

import (
	"strings"
	"testing"

	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
)

func TestRender(t *testing.T) {
	m := Render("es", "ops@example.com", SendAlertArgs{Check: domain.CheckBackupAge, Alert: domain.KindFailing, Detail: "la última copia falló"})
	if m.Subject != "[omni] copia de seguridad: falla" {
		t.Errorf("subject = %q", m.Subject)
	}
	if !strings.Contains(m.Text, "copia de seguridad: la última copia falló") || !strings.Contains(m.Text, "ops status") {
		t.Errorf("text = %q", m.Text)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	en := Render("en", "ops@example.com", SendAlertArgs{Check: domain.CheckJobsStuck, Alert: domain.KindResolved})
	if en.Subject != "[omni] stuck jobs: resolved" {
		t.Errorf("en subject = %q", en.Subject)
	}
	for _, k := range []domain.Kind{domain.KindFailing, domain.KindResolved, domain.KindReminder} {
		for _, l := range []string{"es", "en"} {
			if states[l][k] == "" || bodies[l][k] == "" {
				t.Errorf("missing text for %s %s", l, k)
			}
		}
	}
}
