package workspace

import (
	"net/url"
	"strconv"
	"strings"
)

// URL parsing ----------------------------------------------------------------

// webURL is the part of a WHATWG URL (JavaScript's new URL) the workspace
// reads: protocol ("https:"), host (hostname[:port], default port dropped)
// and port ("" when absent or the scheme's default).
type webURL struct {
	protocol, host, port string
}

// specialSchemes are WHATWG's special schemes with their default ports
// (file has none and may have an empty host).
var specialSchemes = map[string]string{"http": "80", "https": "443", "ws": "80", "wss": "443", "ftp": "21", "file": ""}

// parseWebURL mirrors new URL(raw) closely enough for origins and ports:
// leading/trailing C0-or-space trimmed and tabs/newlines dropped, a scheme
// required, special schemes need a host (any run of slashes after "http:"
// is accepted) and get a lower-cased host, ports must be 0–65535 and the
// scheme's default port is elided. Not mirrored: IDNA/punycode hosts, IPv6
// canonicalisation, backslashes as slashes.
func parseWebURL(raw string) (webURL, bool) {
	s := strings.TrimFunc(raw, func(r rune) bool { return r <= ' ' })
	s = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(s)
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return webURL{}, false
	}
	def, special := specialSchemes[u.Scheme]
	if special && u.Scheme != "file" {
		// "http:host", "http:/host" and "http:///host" all mean http://host.
		if u, err = url.Parse(u.Scheme + "://" + strings.TrimLeft(s[len(u.Scheme)+1:], "/")); err != nil || u.Hostname() == "" {
			return webURL{}, false
		}
	}
	host := u.Hostname()
	if special {
		host = strings.ToLower(host)
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n > 65535 {
			return webURL{}, false
		}
		port = strconv.Itoa(n)
		if special && port == def {
			port = ""
		}
	}
	if port != "" {
		host += ":" + port
	}
	return webURL{protocol: u.Scheme + ":", host: host, port: port}, true
}
