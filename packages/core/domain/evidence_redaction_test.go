package domain

import (
	"maps"
	"testing"
)

// MPT-A03: each listed secret kind is replaced and counted.
func TestRedactEvidenceKinds(t *testing.T) {
	input := "-----BEGIN PRIVATE KEY-----\nsynthetic\n-----END PRIVATE KEY-----\n" +
		"Authorization: Basic YTpi\n" +
		"ghp_abcdefghijklmnopqrstuvwxyz\n" +
		"https://user:synthetic@example.test/path\n" +
		"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.synthetic\n" +
		"4111 1111 1111 1111; 4111 1111 1111 1112; 4111-1111-1111-1111"
	want := "[redacted:private_key]\nAuthorization: Basic [redacted:auth]\n[redacted:token]\n" +
		"https://user:[redacted:url_password]@example.test/path\n[redacted:jwt]\n" +
		"[redacted:card]; 4111 1111 1111 1112; [redacted:card]"
	counts := RedactionCounts{
		RedactionPrivateKey: 1, RedactionAuth: 1, RedactionToken: 1,
		RedactionURLPassword: 1, RedactionJWT: 1, RedactionCard: 2,
	}
	got, gotCounts := RedactEvidence(input)
	if got != want || !maps.Equal(gotCounts, counts) {
		t.Fatalf("redacted text = %q, counts = %v", got, gotCounts)
	}
}

// MPT-A03: short auth values require authorization context.
func TestRedactEvidenceAuthorizationContext(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`Authorization: Bearer short`, `Authorization: Bearer [redacted:auth]`},
		{`curl -H "Authorization: Basic YTpi"`, `curl -H "Authorization: Basic [redacted:auth]"`},
		{`{"authorization": "bearer abc"}`, `{"authorization": "bearer [redacted:auth]"}`},
		{`Bearer AbCDE0123+/_-~==`, `Bearer [redacted:auth]`},
		{`Basic ABCDEFGHIJKLMNOP`, `Basic [redacted:auth]`},
		{`Authorization: Bearer ABCDEFGHIJKLMNOP`, `Authorization: Bearer [redacted:auth]`},
		{`a basic idea or a bearer of news`, `a basic idea or a bearer of news`},
		{`bearer 12345678901234x`, `bearer 12345678901234x`},
	} {
		got, counts := RedactEvidence(tc.input)
		var wantCounts RedactionCounts
		if tc.want != tc.input {
			wantCounts = RedactionCounts{RedactionAuth: 1}
		}
		if got != tc.want || !maps.Equal(counts, wantCounts) {
			t.Errorf("RedactEvidence(%q) = %q, %v; want %q, %v", tc.input, got, counts, tc.want, wantCounts)
		}
	}
}
