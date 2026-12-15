package domain

import (
	"regexp"
	"sort"
	"strings"
)

// RedactionKind identifies a class of secret removed from evidence.
type RedactionKind string

const (
	// RedactionPrivateKey marks private key blocks.
	RedactionPrivateKey RedactionKind = "private_key"
	// RedactionAuth marks bearer and basic authorization values.
	RedactionAuth RedactionKind = "auth"
	// RedactionToken marks tokens with well-known prefixes.
	RedactionToken RedactionKind = "token"
	// RedactionURLPassword marks passwords in URLs.
	RedactionURLPassword RedactionKind = "url_password"
	// RedactionJWT marks JSON Web Tokens.
	RedactionJWT RedactionKind = "jwt"
	// RedactionCard marks card numbers that pass the Luhn check.
	RedactionCard RedactionKind = "card"
)

// RedactionCounts counts replacements by secret kind.
type RedactionCounts map[RedactionKind]int

type redactionMark struct {
	start, end int
	kind       RedactionKind
}

const authorizationScheme = `(?:bearer|basic)[\t ]+`
const authorizationToken = `[a-z0-9._~+/=-]`

var evidenceSecretPatterns = []struct {
	kind    RedactionKind
	pattern *regexp.Regexp
	group   int
}{
	{RedactionPrivateKey, regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----.*?-----END (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`), 0},
	{RedactionAuth, regexp.MustCompile(`(?i)(?:^|[\s"'])authorization:[\t ]*` + authorizationScheme + `(` + authorizationToken + `+)`), 1},
	{RedactionAuth, regexp.MustCompile(`(?i)"authorization"\s*:\s*"` + authorizationScheme + `(` + authorizationToken + `+)`), 1},
	{RedactionAuth, regexp.MustCompile(`(?i)\b` + authorizationScheme + `(` + authorizationToken + `{16,})`), 1},
	{RedactionToken, regexp.MustCompile(`\b(?:sk-(?:proj-|svcacct-|ant-)?[A-Za-z0-9_-]{12,}|(?:github_pat_|gh[pousr]_|xox[baprs]-|glpat-|npm_|pypi-|hf_|sk_live_|rk_live_|SG\.|AIza)[A-Za-z0-9_.-]{12,}|(?:AKIA|ASIA)[A-Z0-9]{16})\b`), 0},
	{RedactionURLPassword, regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s/:@?#]+:([^\s/@?#]+)@`), 1},
	{RedactionJWT, regexp.MustCompile(`\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`), 0},
	{RedactionCard, regexp.MustCompile(`[0-9](?:[ -]?[0-9])+`), 0},
}

// RedactEvidence replaces detected secrets with markers and counts them by kind.
func RedactEvidence(text string) (string, RedactionCounts) {
	redacted, marks := redactEvidence(text)
	counts := make(RedactionCounts)
	for _, mark := range marks {
		counts[mark.kind]++
	}
	return redacted, counts
}

func redactEvidence(text string) (string, []redactionMark) {
	var matches []redactionMark
	for _, rule := range evidenceSecretPatterns {
		for _, match := range rule.pattern.FindAllStringSubmatchIndex(text, -1) {
			start, end := match[2*rule.group], match[2*rule.group+1]
			if rule.kind == RedactionCard && !validCardNumber(text[start:end]) {
				continue
			}
			matches = append(matches, redactionMark{start: start, end: end, kind: rule.kind})
		}
	}
	if len(matches) == 0 {
		return text, nil
	}
	sort.SliceStable(matches, func(left, right int) bool {
		return matches[left].start < matches[right].start
	})
	var output strings.Builder
	var marks []redactionMark
	last := 0
	for index := 0; index < len(matches); {
		match := matches[index]
		index++
		for index < len(matches) && matches[index].start < match.end {
			match.end = max(match.end, matches[index].end)
			index++
		}
		output.WriteString(text[last:match.start])
		start := output.Len()
		output.WriteString("[redacted:" + string(match.kind) + "]")
		marks = append(marks, redactionMark{start: start, end: output.Len(), kind: match.kind})
		last = match.end
	}
	output.WriteString(text[last:])
	return output.String(), marks
}

func validCardNumber(candidate string) bool {
	count, sum := 0, 0
	for index := len(candidate) - 1; index >= 0; index-- {
		character := candidate[index]
		if character == ' ' || character == '-' {
			continue
		}
		digit := int(character - '0')
		if count%2 != 0 {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		count++
		sum += digit
	}
	return count >= 13 && count <= 19 && sum%10 == 0
}
