package domain

import (
	"strconv"
	"strings"
)

// Portable core may not import net or net/url, so gateway addresses are
// parsed here with string rules that cover what a memory gateway address
// needs: an http(s) scheme, a host or IP literal, an optional port and path.

// memoryEndpointHost returns the lowercased host of an http(s) gateway URL,
// with IPv6 brackets removed. It rejects user info, empty hosts and ports
// outside 1-65535.
func memoryEndpointHost(endpoint string) (string, error) {
	scheme, rest, ok := strings.Cut(endpoint, "://")
	if !ok {
		return "", ErrMemoryEndpoint
	}
	if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" {
		return "", ErrMemoryEndpoint
	}
	authority := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority = rest[:end]
	}
	if strings.Contains(authority, "@") {
		return "", ErrMemoryEndpoint
	}
	host, port := authority, ""
	if strings.HasPrefix(authority, "[") {
		end := strings.Index(authority, "]")
		if end < 0 {
			return "", ErrMemoryEndpoint
		}
		host = authority[1:end]
		switch tail := authority[end+1:]; {
		case tail == "":
		case strings.HasPrefix(tail, ":"):
			port = tail[1:]
			if port == "" {
				return "", ErrMemoryEndpoint
			}
		default:
			return "", ErrMemoryEndpoint
		}
		if !validIPv6(host) {
			return "", ErrMemoryEndpoint
		}
	} else if before, after, found := strings.Cut(authority, ":"); found {
		host, port = before, after
		if port == "" {
			return "", ErrMemoryEndpoint
		}
	}
	host = strings.ToLower(host)
	if host == "" || !validEvidenceHost(host) {
		return "", ErrMemoryEndpoint
	}
	if port != "" {
		if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
			return "", ErrMemoryEndpoint
		}
	}
	return host, nil
}

// validIPv6 accepts an IPv6 literal in text form, including one "::"
// and an embedded dotted IPv4 tail. Zones are rejected.
func validIPv6(host string) bool {
	if host == "" || strings.ContainsAny(host, "%") {
		return false
	}
	if strings.Count(host, "::") > 1 {
		return false
	}
	compressed := strings.Contains(host, "::")
	groups := strings.Split(host, ":")
	words := 0
	for i, group := range groups {
		if group == "" {
			// Empty groups only come from "::" (start, middle or end).
			if !compressed {
				return false
			}
			continue
		}
		if i == len(groups)-1 && strings.Contains(group, ".") {
			if !validIPv4(group) {
				return false
			}
			words += 2
			continue
		}
		if len(group) > 4 {
			return false
		}
		if _, err := strconv.ParseUint(group, 16, 16); err != nil {
			return false
		}
		words++
	}
	if compressed {
		return words < 8
	}
	return words == 8
}

func validIPv4(host string) bool {
	parts := strings.Split(host, ".")
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 3 || (len(part) > 1 && part[0] == '0') {
			return false
		}
		if number, err := strconv.ParseUint(part, 10, 8); err != nil || number > 255 {
			return false
		}
	}
	return true
}
