package context

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetRouteTemplate(t *testing.T) {
	inst := LoadForUnitTests(nil)
	t.Cleanup(UnloadForUnitTests)

	for path, want := range map[string]string{
		"/":                        "/",
		"/static/":                 "/static",
		"/{category}/{slug}.{ext}": "/:category/:slug.:ext",
		"/{!page2}/{clé}":          "/:page2/:clé",
	} {
		require.True(t, SetRouteTemplate(inst, path))
		require.Equal(t, want, GetContext(inst).RouteTemplate)
	}

	require.True(t, SetRouteTemplate(inst, "/items/{id}"))
	for _, path := range []string{"", "items/{id}", "//host/path", "/items?key=value", "/items#part", "/bad\x00path"} {
		require.False(t, SetRouteTemplate(inst, path))
		require.Equal(t, "/items/:id", GetContext(inst).RouteTemplate)
	}
	Clear(inst)
	require.Empty(t, GetContext(inst).RouteTemplate)
}
