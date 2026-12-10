package context

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetSymfonyRoute(t *testing.T) {
	inst := LoadForUnitTests(map[string]string{"route": "/app/test%2B1"})
	t.Cleanup(UnloadForUnitTests)

	for path, want := range map[string]string{
		"/":                        "/",
		"/static/":                 "/static",
		"/{category}/{slug}.{ext}": "/:category/:slug.:ext",
		"/{!page2}/{clé}":          "/:page2/:clé",
	} {
		require.True(t, SetSymfonyRoute(inst, "/app/test+1", "", path))
		require.Equal(t, want, GetContext(inst).RouteTemplate)
	}

	require.True(t, SetSymfonyRoute(inst, "/test+1", "/app", "/items/{id}"))
	require.False(t, SetSymfonyRoute(inst, "/other", "", "/other"))
	for _, path := range []string{"", "items/{id}", "//host/path", "/items?key=value", "/items#part", "/bad\x00path"} {
		require.False(t, SetSymfonyRoute(inst, "/app/test+1", "", path))
		require.Equal(t, "/app/items/:id", GetContext(inst).RouteTemplate)
	}
	Clear(inst)
	require.Empty(t, GetContext(inst).RouteTemplate)
	TestContext["route"] = "/app%/test%2B1"
	require.True(t, SetSymfonyRoute(inst, "/test+1", "/app%", "/items/{id}"))
	require.Equal(t, "/app%/items/:id", GetContext(inst).RouteTemplate)
}
