package reconciliation

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
)

// KeepSecrets gives the header values a caller left masked the ones already stored, as
// long as they still go to the same place.
//
// Whoever may edit a source cannot read its credential. If the credential followed the
// source to any address they type, they could: they would point it at a server of their
// own and wait for the next pull. So a change of kind, of the URL's host or of the allowed
// hosts takes the secret again from whoever has it.
func (s *Source) KeepSecrets(stored *Source) error {
	if !s.sameDestination(stored) {
		var missing []string
		for name, value := range s.Config.Headers {
			if _, ok := stored.Config.Headers[name]; ok && IsMasked(value) {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return fmt.Errorf("%w: the source now sends its credentials somewhere else (kind, url host or allowed_hosts changed); "+
				"send the value of these headers again: %s", ErrInvalidSource, strings.Join(missing, ", "))
		}
	}
	s.Config = s.Config.mergeSecrets(stored.Config)
	return nil
}

func (s *Source) sameDestination(other *Source) bool {
	return s.Kind == other.Kind && origin(s.Config.URL) == origin(other.Config.URL) &&
		slices.Equal(hostSet(s.Config.AllowedHosts), hostSet(other.Config.AllowedHosts))
}

// origin is the scheme, host and port a URL connects to. The scheme is part of it because
// without TLS the credential goes to whoever is on the way. A URL that cannot be read is
// only equal to itself.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	scheme, port := strings.ToLower(u.Scheme), u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[scheme]
	}
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

func hostSet(hosts []string) []string {
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, strings.ToLower(strings.TrimSpace(h)))
	}
	sort.Strings(out)
	return slices.Compact(out)
}
