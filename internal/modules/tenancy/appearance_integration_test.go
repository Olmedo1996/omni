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

type imagesBody struct {
	LogoLightURL *string `json:"logo_light_url"`
	LogoDarkURL  *string `json:"logo_dark_url"`
	FaviconURL   *string `json:"favicon_url"`
	Version      int     `json:"version"`
}

func TestAppearance_Images(t *testing.T) {
	tm := newTeam(t)
	png := []byte("\x89PNG\r\n\x1a\n" + "rest of a small image")
	const path = "/api/v1/tenant/appearance/images/logo_light"

	require.Equal(t, "not_found", testkit.Code(t, tm.agnt.Do(http.MethodGet, path, ""), http.StatusNotFound))
	require.Equal(t, "forbidden", testkit.Code(t, tm.agnt.Upload(path, "file", "logo.png", png), http.StatusForbidden))
	// Never SVG, which can carry scripts; nothing but the three images.
	require.Equal(t, "validation_failed", testkit.Code(t, tm.admin.Upload(path, "file", "logo.svg", []byte("<svg/>")), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusNotFound, tm.admin.Upload("/api/v1/tenant/appearance/images/banner", "file", "b.png", png).Code)

	got := testkit.Decode[imagesBody](t, tm.admin.Upload(path, "file", "logo.png", png), http.StatusOK)
	require.NotNil(t, got.LogoLightURL)
	require.Nil(t, got.LogoDarkURL)
	require.Equal(t, 1, got.Version, "an image leaves the colours' version alone")

	// Everyone in the company gets it, with its type and a long cache.
	res := tm.agnt.Do(http.MethodGet, *got.LogoLightURL, "")
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "image/png", res.Header().Get("Content-Type"))
	require.Contains(t, res.Header().Get("Cache-Control"), "immutable")
	require.Equal(t, png, res.Body.Bytes())

	gone := testkit.Decode[imagesBody](t, tm.admin.Do(http.MethodDelete, path, ""), http.StatusOK)
	require.Nil(t, gone.LogoLightURL)
	require.Equal(t, "not_found", testkit.Code(t, tm.agnt.Do(http.MethodGet, path, ""), http.StatusNotFound))
}
