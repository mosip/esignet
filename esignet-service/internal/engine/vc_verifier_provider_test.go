package engine

/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

func b64(t *testing.T, v interface{}) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func sdJWTPresentation(t *testing.T, payload map[string]interface{}, disclosures ...[]interface{}) json.RawMessage {
	t.Helper()
	s := b64(t, map[string]string{"alg": "ES256"}) + "." + b64(t, payload) + ".sig~"
	for _, d := range disclosures {
		s += b64(t, d) + "~"
	}
	raw, _ := json.Marshal(s)
	return raw
}

func TestNewVCVerifierProviders_RegistersSDJWT(t *testing.T) {
	m := NewVCVerifierProviders(nil)
	if _, ok := m[FormatSDJWTVC]; !ok {
		t.Fatalf("expected %q verifier to be registered", FormatSDJWTVC)
	}
}

func TestDummySDJWTVerifier_Verify(t *testing.T) {
	v := newDummySDJWTVCVerifier(nil)
	pres := sdJWTPresentation(t,
		map[string]interface{}{"iss": "https://issuer", "vct": "IdentityCredential", "_sd": []string{"x"}, "_sd_alg": "sha-256"},
		[]interface{}{"salt", "individual_id", "1234"},
		[]interface{}{"salt", "name", "Jane"},
		[]interface{}{"salt", "array-elem"},
	)

	got, err := v.Verify(context.Background(), pres, providers.VCVerifierParams{SubjectClaim: "individual_id"})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.Format != FormatSDJWTVC || got.Issuer != "https://issuer" || got.Subject != "1234" ||
		len(got.Type) != 1 || got.Type[0] != "IdentityCredential" {
		t.Fatalf("unexpected credential: %+v", got)
	}
	if got.Claims["name"] != "Jane" {
		t.Fatalf("expected disclosed claim, got %v", got.Claims)
	}
	if _, ok := got.Claims["_sd"]; ok {
		t.Fatal("_sd should be stripped")
	}
}

func TestDummySDJWTVerifier_Errors(t *testing.T) {
	v := newDummySDJWTVCVerifier(nil)
	cases := map[string]json.RawMessage{
		"not a string":   json.RawMessage(`{"a":1}`),
		"empty":          json.RawMessage(`""`),
		"bad jwt":        json.RawMessage(`"abc~"`),
		"bad disclosure": json.RawMessage(`"` + b64(t, map[string]string{}) + `.` + b64(t, map[string]string{}) + `.s~!!~"`),
	}
	for name, pres := range cases {
		if _, err := v.Verify(context.Background(), pres, providers.VCVerifierParams{}); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	// Missing configured subject claim.
	pres := sdJWTPresentation(t, map[string]interface{}{"iss": "i"})
	if _, err := v.Verify(context.Background(), pres, providers.VCVerifierParams{SubjectClaim: "a.b"}); err == nil {
		t.Error("expected missing subject claim error")
	}
}
