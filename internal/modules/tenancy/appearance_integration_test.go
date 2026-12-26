//go:build integration

package tenancy_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type appearanceBody struct {
	PrimaryColor *string `json:"primary_color"`
	Radius       string  `json:"radius"`
	FontSize     string  `json:"font_size"`
	Version      int     `json:"version"`
}

func TestAppearance_ReadSaveAndConflict(t *testing.T) {
	tm := newTeam(t)
	// Everyone reads it: each person's panel wears it (spec 0057 §3).
	got := testkit.Decode[appearanceBody](t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant/appearance", ""), http.StatusOK)
	require.Equal(t, appearanceBody{Radius: "medium", FontSize: "normal", Version: 1}, got)

	for _, c := range []*client{tm.agnt, tm.super} {
		require.Equal(t, "forbidden", testkit.Code(t, c.Do(http.MethodPut, "/api/v1/tenant/appearance",
			`{"primary_color":"#123456","radius":"round","font_size":"large","version":1}`), http.StatusForbidden))
	}

	got = testkit.Decode[appearanceBody](t, tm.admin.Do(http.MethodPut, "/api/v1/tenant/appearance",
		`{"primary_color":"#6E62CD","radius":"round","font_size":"large","version":1}`), http.StatusOK)
	require.NotNil(t, got.PrimaryColor)
	require.Equal(t, appearanceBody{PrimaryColor: got.PrimaryColor, Radius: "round", FontSize: "large", Version: 2}, got)
	require.Equal(t, "#6e62cd", *got.PrimaryColor)
	again := testkit.Decode[appearanceBody](t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant/appearance", ""), http.StatusOK)
	require.Equal(t, got, again)

	// A second save with the old version loses; the general settings keep their own version.
	require.Equal(t, "version_conflict", testkit.Code(t, tm.admin.Do(http.MethodPut, "/api/v1/tenant/appearance",
		`{"radius":"soft","font_size":"normal","version":1}`), http.StatusConflict))
	testkit.Decode[tenantBody](t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"Acme 2","version":1}`), http.StatusOK)
	require.Equal(t, "validation_failed", testkit.Code(t, tm.admin.Do(http.MethodPut, "/api/v1/tenant/appearance",
		`{"primary_color":"red","radius":"round","font_size":"large","version":2}`), http.StatusUnprocessableEntity))

	// An empty colour goes back to Omni's.
	got = testkit.Decode[appearanceBody](t, tm.admin.Do(http.MethodPut, "/api/v1/tenant/appearance",
		`{"primary_color":"","radius":"medium","font_size":"normal","version":2}`), http.StatusOK)
	require.Equal(t, appearanceBody{Radius: "medium", FontSize: "normal", Version: 3}, got)
}
