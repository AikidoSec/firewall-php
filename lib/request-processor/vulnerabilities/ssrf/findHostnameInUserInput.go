package ssrf

import (
	"main/helpers"
	"strings"
)

func findHostnameInUserInput(userInput string, hostname string, port uint32) bool {

	if len(userInput) <= 1 {
		return false
	}

	userInput = helpers.ExtractResourceOrOriginal(userInput)

	// One scheme is enough because it only supplies the default port (80 or 443).
	// Any other port must be explicit in the input.
	scheme := "http://"
	if port == 443 {
		scheme = "https://"
	}
	variants := []string{userInput, scheme + userInput}

	for _, variant := range variants {
		userInputURL := helpers.TryParseURL(variant)
		// https://datatracker.ietf.org/doc/html/rfc3986#section-3.2.2
		// "The host subcomponent is case-insensitive."
		if userInputURL != nil && strings.EqualFold(userInputURL.Hostname(), hostname) {
			userPort := helpers.GetPortFromURL(userInputURL)

			if port == 0 {
				/* If we couldn't extract the port from the original URL (maybe the scheme is not http or https, or the port is not present in the URL)
				or the port was not provided with the outgoing request function, we just skip the comparison of the ports. */
				return true
			}

			if userPort == port {
				return true
			}
		}
	}

	return false
}
