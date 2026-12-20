package tui

import (
	"strconv"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// nonHTTPPorts are well-known remote ports that do not speak HTTP (databases,
// brokers, mail, ssh...). Their forwards are never shown as http:// URLs and
// are never opened in a browser.
var nonHTTPPorts = map[forwarding.Port]struct{}{
	22: {}, 25: {}, 53: {}, 110: {}, 143: {}, 389: {}, 636: {},
	1433: {}, 1521: {}, 2181: {}, 3306: {}, 4222: {}, 5432: {}, 5672: {},
	6379: {}, 6380: {}, 7687: {}, 9042: {}, 9092: {}, 11211: {},
	26257: {}, 27017: {},
}

// endpoint describes how a forward is reached from the local machine.
type endpoint struct {
	// Display is what the URL column shows: a URL for HTTP(S) services, else
	// "localhost:<port>".
	Display string
	// URL is the browsable URL; empty when the service is not HTTP(S).
	URL string
}

// HTTP reports whether the endpoint can be opened in a browser.
func (e endpoint) HTTP() bool { return e.URL != "" }

// classify builds the endpoint for a remote port forwarded to a local port.
func classify(remote, local forwarding.Port) endpoint {
	lp := strconv.Itoa(int(local))
	if _, ok := nonHTTPPorts[remote]; ok {
		return endpoint{Display: "localhost:" + lp}
	}
	scheme := "http"
	if remote == 443 || remote == 8443 {
		scheme = "https"
	}
	u := scheme + "://localhost:" + lp
	return endpoint{Display: u, URL: u}
}
