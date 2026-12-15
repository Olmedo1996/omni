package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

func codes(rs []domain.Reason) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Code
	}
	return out
}

func TestEvaluateHealth_States(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { t := now.Add(-d); return &t }
	in := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	hours := func(h int) *int { return &h }

	for name, tc := range map[string]struct {
		in    domain.HealthInput
		state domain.HealthState
		codes []string
	}{
		"nothing":            {domain.HealthInput{}, domain.HealthOK, nil},
		"invalid token":      {domain.HealthInput{CredentialsInvalid: true}, domain.HealthProblem, []string{domain.ReasonCredentialsInvalid}},
		"restricted number":  {domain.HealthInput{Report: &domain.HealthReport{Restricted: true}}, domain.HealthProblem, []string{domain.ReasonPhoneRestricted}},
		"low quality":        {domain.HealthInput{Report: &domain.HealthReport{QualityLow: true}}, domain.HealthWarning, []string{domain.ReasonQualityLow}},
		"webhook moved":      {domain.HealthInput{Report: &domain.HealthReport{WebhookMoved: true}}, domain.HealthProblem, []string{domain.ReasonWebhookMoved}},
		"recent error":       {domain.HealthInput{Report: &domain.HealthReport{DeliveryErrorAt: ago(time.Hour)}}, domain.HealthWarning, []string{domain.ReasonDeliveryErrors}},
		"old error":          {domain.HealthInput{Report: &domain.HealthReport{DeliveryErrorAt: ago(7 * time.Hour)}}, domain.HealthOK, nil},
		"token expiring":     {domain.HealthInput{Report: &domain.HealthReport{TokenExpiresAt: in(4 * 24 * time.Hour)}}, domain.HealthWarning, []string{domain.ReasonTokenExpiring}},
		"token far":          {domain.HealthInput{Report: &domain.HealthReport{TokenExpiresAt: in(30 * 24 * time.Hour)}}, domain.HealthOK, nil},
		"failed receipts":    {domain.HealthInput{Receipts: domain.ReceiptSignals{Failed: 1}}, domain.HealthProblem, []string{domain.ReasonReceiptsFailing}},
		"backlog":            {domain.HealthInput{Receipts: domain.ReceiptSignals{StalePending: 2}}, domain.HealthWarning, []string{domain.ReasonReceiptsBacklog}},
		"two unknown":        {domain.HealthInput{UnknownStreak: 2}, domain.HealthOK, nil},
		"three unknown":      {domain.HealthInput{UnknownStreak: 3}, domain.HealthWarning, []string{domain.ReasonCheckFailing}},
		"silent":             {domain.HealthInput{SilenceHours: hours(2), Receipts: domain.ReceiptSignals{LastReceivedAt: ago(3 * time.Hour)}}, domain.HealthWarning, []string{domain.ReasonSilent}},
		"not silent yet":     {domain.HealthInput{SilenceHours: hours(2), Receipts: domain.ReceiptSignals{LastReceivedAt: ago(time.Hour)}}, domain.HealthOK, nil},
		"never received":     {domain.HealthInput{SilenceHours: hours(2)}, domain.HealthOK, nil},
		"no silence setting": {domain.HealthInput{Receipts: domain.ReceiptSignals{LastReceivedAt: ago(300 * time.Hour)}}, domain.HealthOK, nil},
		"worst wins": {domain.HealthInput{CredentialsInvalid: true, Report: &domain.HealthReport{QualityLow: true}},
			domain.HealthProblem, []string{domain.ReasonCredentialsInvalid, domain.ReasonQualityLow}},
	} {
		tc.in.Now = now
		state, reasons := domain.EvaluateHealth(tc.in)
		require.Equal(t, tc.state, state, name)
		require.Equal(t, tc.codes, codesOrNil(reasons), name)
	}
}

func codesOrNil(rs []domain.Reason) []string {
	if len(rs) == 0 {
		return nil
	}
	return codes(rs)
}

func TestEvaluateHealth_KeepsSince(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	before := now.Add(-48 * time.Hour)
	_, reasons := domain.EvaluateHealth(domain.HealthInput{
		Now: now, CredentialsInvalid: true, UnknownStreak: 3,
		Previous: []domain.Reason{{Code: domain.ReasonCredentialsInvalid, Since: before}, {Code: domain.ReasonSilent, Since: before}},
	})
	require.Equal(t, []domain.Reason{
		{Code: domain.ReasonCredentialsInvalid, Since: before},
		{Code: domain.ReasonCheckFailing, Since: now},
	}, reasons)
}

func TestDecideAlert(t *testing.T) {
	for name, tc := range map[string]struct {
		notified domain.HealthState
		alerted  bool
		state    domain.HealthState
		want     domain.HealthAlert
	}{
		"first ok":              {"", false, domain.HealthOK, domain.HealthAlert{Notify: true}},
		"same ok":               {domain.HealthOK, false, domain.HealthOK, domain.HealthAlert{}},
		"to warning":            {domain.HealthOK, false, domain.HealthWarning, domain.HealthAlert{Notify: true}},
		"to problem":            {domain.HealthOK, false, domain.HealthProblem, domain.HealthAlert{Notify: true, Email: domain.HealthEmailProblem, AlertedProblem: true}},
		"still problem":         {domain.HealthProblem, true, domain.HealthProblem, domain.HealthAlert{AlertedProblem: true}},
		"problem to warning":    {domain.HealthProblem, true, domain.HealthWarning, domain.HealthAlert{Notify: true, AlertedProblem: true}},
		"then ok: recovered":    {domain.HealthWarning, true, domain.HealthOK, domain.HealthAlert{Notify: true, Email: domain.HealthEmailRecovered}},
		"warning to ok: silent": {domain.HealthWarning, false, domain.HealthOK, domain.HealthAlert{Notify: true}},
		"unknown says nothing":  {domain.HealthOK, true, domain.HealthUnknown, domain.HealthAlert{AlertedProblem: true}},
	} {
		require.Equal(t, tc.want, domain.DecideAlert(tc.notified, tc.alerted, tc.state), name)
	}
}

func TestNextCheck(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	require.Equal(t, now.Add(6*time.Hour), domain.NextCheck(now, false, 0, 0))
	require.Equal(t, now.Add(15*time.Minute), domain.NextCheck(now, true, 1, 0))
	require.Equal(t, now.Add(30*time.Minute), domain.NextCheck(now, true, 2, 0))
	require.Equal(t, now.Add(6*time.Hour), domain.NextCheck(now, true, 20, 0), "capped")
	require.Equal(t, now.Add(2*time.Hour), domain.NextCheck(now, true, 1, 2*time.Hour), "Retry-After wins")
}

func TestSanitizeDetails(t *testing.T) {
	in := map[string]string{
		"quality": "GREEN", "Bad Key": "x", "empty": "", "long": strings.Repeat("a", 65),
	}
	for i := range 20 {
		in["k"+string(rune('a'+i))] = "v"
	}
	out := domain.SanitizeDetails(in)
	require.Len(t, out, domain.MaxHealthDetails)
	require.NotContains(t, out, "Bad Key")
	require.NotContains(t, out, "empty")
	require.NotContains(t, out, "long")
	require.Equal(t, "v", out["ka"])
}

func TestRetryAfterError(t *testing.T) {
	err := &domain.RetryAfterError{After: time.Minute}
	require.ErrorIs(t, err, domain.ErrUnavailable)
	require.Equal(t, time.Minute, domain.RetryAfter(err))
	require.Zero(t, domain.RetryAfter(domain.ErrUnavailable))
}
