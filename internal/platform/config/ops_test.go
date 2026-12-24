package config

import "testing"

func TestLoadOps(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	var cfg Config
	if err := loadOps(&cfg, env(nil)); err != nil || cfg.Ops.AlertEmail != "" || cfg.Ops.AlertLocale != "es" {
		t.Fatalf("defaults: %+v, %v", cfg.Ops, err)
	}
	if err := loadOps(&cfg, env(map[string]string{"OPS_ALERT_EMAIL": "ops@example.com", "OPS_ALERT_LOCALE": "en"})); err != nil || cfg.Ops.AlertEmail != "ops@example.com" || cfg.Ops.AlertLocale != "en" {
		t.Fatalf("set: %+v, %v", cfg.Ops, err)
	}
	for _, bad := range []map[string]string{
		{"OPS_ALERT_EMAIL": "Ops <ops@example.com>"},
		{"OPS_ALERT_EMAIL": "not an email"},
		{"OPS_ALERT_LOCALE": "fr"},
	} {
		if err := loadOps(&cfg, env(bad)); err == nil {
			t.Errorf("%v: no error", bad)
		}
	}
}
