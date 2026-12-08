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
		require.True(t, SetSymfonyRoute(inst, "/app/test+1", "", path, "", nil))
		require.Equal(t, want, GetContext(inst).RouteTemplate)
	}

	require.True(t, SetSymfonyRoute(inst, "/test+1", "/app", "/items/{id}", "", nil))
	require.False(t, SetSymfonyRoute(inst, "/other", "", "/other", "", nil))
	for _, path := range []string{"", "items/{id}", "//host/path", "/items?key=value", "/items#part", "/bad\x00path"} {
		require.False(t, SetSymfonyRoute(inst, "/app/test+1", "", path, "", nil))
		require.Equal(t, "/app/items/:id", GetContext(inst).RouteTemplate)
	}
	Clear(inst)
	require.Empty(t, GetContext(inst).RouteTemplate)
	TestContext["route"] = "/app%/test%2B1"
	require.True(t, SetSymfonyRoute(inst, "/test+1", "/app%", "/items/{id}", "", nil))
	require.Equal(t, "/app%/items/:id", GetContext(inst).RouteTemplate)
}

func TestCompiledRoute(t *testing.T) {
	require.Equal(t, "/pairs/{left}-{right}", compiledRoute("/pairs/a-a", "a./pairs/a-a", []RouteCapture{
		{"host", 2, 10}, {"host", 0, 1}, {"left", 9, 1}, {"right", 11, 1},
	}))
	require.Equal(t, "/item/{id}", compiledRoute("/item/42", "/item/42", []RouteCapture{{"id", 6, 2}, {"page", -1, 0}}))
	require.Empty(t, compiledRoute("/item/42", "/other/42", nil))
	require.Empty(t, compiledRoute("/item/42", "/item/42", []RouteCapture{{"id", 6, 3}}))
	require.Empty(t, compiledRoute("/item/42", "/item/42", []RouteCapture{{"id", 6, 2}, {"other", 7, 1}}))
}
