package cloud

import (
	. "main/aikido_types"
	"main/constants"
	"main/log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendCloudRequestNoContent(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer api.Close()

	server := &ServerData{
		AikidoConfig: AikidoConfigData{Token: "AIK_TEST"},
		Logger:       log.CreateLogger("test", "ERROR", false),
	}
	body, err := SendCloudRequest(server, api.URL, "/", http.MethodGet, nil, constants.CloudRequestTimeoutInMs)
	require.NoError(t, err)
	require.Nil(t, body)
}
