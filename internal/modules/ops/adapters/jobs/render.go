package jobs

import (
	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

// labels name each check for the operator, in es and en.
var labels = map[string]map[string]string{
	"es": {
		domain.CheckJobsDiscarded: "trabajos descartados",
		domain.CheckJobsStuck:     "trabajos atascados",
		domain.CheckWALArchive:    "archivo del WAL",
		domain.CheckBackupAge:     "copia de seguridad",
	},
	"en": {
		domain.CheckJobsDiscarded: "discarded jobs",
		domain.CheckJobsStuck:     "stuck jobs",
		domain.CheckWALArchive:    "WAL archive",
		domain.CheckBackupAge:     "backup",
	},
}

var states = map[string]map[domain.Kind]string{
	"es": {domain.KindFailing: "falla", domain.KindResolved: "resuelto", domain.KindReminder: "sigue fallando"},
	"en": {domain.KindFailing: "failing", domain.KindResolved: "resolved", domain.KindReminder: "still failing"},
}

var bodies = map[string]map[domain.Kind]string{
	"es": {
		domain.KindFailing:  "Un chequeo de tu instalación de omni empezó a fallar.",
		domain.KindResolved: "Un chequeo de tu instalación de omni volvió a estar bien.",
		domain.KindReminder: "Un chequeo de tu instalación de omni sigue fallando desde ayer.",
	},
	"en": {
		domain.KindFailing:  "A check of your omni installation started failing.",
		domain.KindResolved: "A check of your omni installation is fine again.",
		domain.KindReminder: "A check of your omni installation is still failing since yesterday.",
	},
}

var footers = map[string]string{
	"es": "Estado de todos los chequeos: docker compose run --rm cli ops status\nGuía: docs/guides/self-hosting/ALERTS.md",
	"en": "State of every check: docker compose run --rm cli ops status\nGuide: docs/guides/self-hosting/ALERTS.md",
}

// Render returns the alert email in locale (es unless "en"). It is plain text: the detail
// holds only check names, counts and times.
func Render(locale, to string, a SendAlertArgs) mail.Message {
	if locale != "en" {
		locale = "es"
	}
	label := labels[locale][a.Check]
	if label == "" {
		label = a.Check
	}
	text := bodies[locale][a.Alert] + "\n\n" + label
	if a.Detail != "" {
		text += ": " + a.Detail
	}
	text += "\n\n" + footers[locale] + "\n"
	return mail.Message{To: to, Subject: "[omni] " + label + ": " + states[locale][a.Alert], Text: text}
}
