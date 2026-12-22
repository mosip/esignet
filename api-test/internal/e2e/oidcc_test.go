/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mosip/esignet/api-test/internal/esignet"
	"github.com/mosip/esignet/api-test/internal/result"
)

func TestResolveFlowOIDCCFields(t *testing.T) {
	plan, err := resolveFlow(ClientConfig{}, &FlowSpec{
		ExtraParams:        map[string]string{"acr_values": "a b", "ui_locales": "se", "extra": "foobar"},
		RequestObject:      "Unsigned",
		CodeReuse:          &CodeReuse{DelaySeconds: 30},
		UserinfoMethod:     "POST_HEADER",
		PromptNoneFollowup: false,
	})
	if err != nil {
		t.Fatalf("resolveFlow: %v", err)
	}
	if plan.extraParams["acr_values"] != "a b" || plan.extraParams["extra"] != "foobar" {
		t.Errorf("extraParams = %v", plan.extraParams)
	}
	if !plan.requestObject || !plan.codeReuse || plan.codeReuseDelay != 30*time.Second || plan.userinfoMethod != userinfoPostHeader {
		t.Errorf("plan = %+v", plan)
	}

	// The default presents the token the way every other scenario always has.
	if def, _ := resolveFlow(ClientConfig{}, nil); def.userinfoMethod != userinfoGet {
		t.Errorf("default userinfo method = %q, want %q", def.userinfoMethod, userinfoGet)
	}
}

func TestResolveFlowRejectsBadOIDCCSpecs(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  ClientConfig
		flow FlowSpec
	}{
		{"reserved state", ClientConfig{}, FlowSpec{ExtraParams: map[string]string{"state": "x"}}},
		{"reserved prompt, any case", ClientConfig{}, FlowSpec{ExtraParams: map[string]string{"Prompt": "none"}}},
		{"reserved claims", ClientConfig{}, FlowSpec{ExtraParams: map[string]string{"claims": "{}"}}},
		{"reserved request", ClientConfig{}, FlowSpec{ExtraParams: map[string]string{"request": "x"}}},
		{"unknown request_object form", ClientConfig{}, FlowSpec{RequestObject: "signed"}},
		{"unknown userinfo method", ClientConfig{}, FlowSpec{UserinfoMethod: "put"}},
		{"negative reuse delay", ClientConfig{}, FlowSpec{CodeReuse: &CodeReuse{DelaySeconds: -1}}},
		{"reuse delay too long", ClientConfig{}, FlowSpec{CodeReuse: &CodeReuse{DelaySeconds: maxCodeReuseDelay + 1}}},
		{"request object on a PAR client", ClientConfig{RequirePAR: true}, FlowSpec{RequestObject: "unsigned"}},
		{"body token on a DPoP client", ClientConfig{DPoPBound: true}, FlowSpec{UserinfoMethod: "post_body"}},
		{"prompt=none on a PAR client", ClientConfig{RequirePAR: true}, FlowSpec{PromptNoneFollowup: true}},
		{"prompt=none with a request object", ClientConfig{}, FlowSpec{PromptNoneFollowup: true, RequestObject: "unsigned"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := resolveFlow(tc.cfg, &tc.flow); err == nil {
				t.Error("resolveFlow accepted it")
			}
		})
	}
}

func TestScenarioConfigErrorRejectsFollowupsOnNegativeCases(t *testing.T) {
	for _, f := range []*FlowSpec{{CodeReuse: &CodeReuse{}}, {PromptNoneFollowup: true}} {
		sc := Scenario{Name: "n", AuthFactor: "otp", ExpectLoginFailure: true, Flow: f}
		if scenarioConfigError(sc) == "" {
			t.Errorf("flow %+v with expect_login_failure was accepted", f)
		}
		sc.ExpectLoginFailure = false
		if msg := scenarioConfigError(sc); msg != "" {
			t.Errorf("flow %+v on a positive case refused: %s", f, msg)
		}
	}
}

func TestUnsignedRequestObject(t *testing.T) {
	params := url.Values{
		"response_type": {"code"}, "client_id": {"cid-1"}, "scope": {"openid"},
		"redirect_uri": {"https://rp/cb"}, "state": {"st-1"}, "nonce": {"no-1"},
		"claims": {`{"userinfo":{"name":{"essential":true}}}`},
	}
	ro, err := unsignedRequestObject(params, "cid-1", "https://issuer")
	if err != nil {
		t.Fatalf("unsignedRequestObject: %v", err)
	}
	parts := strings.Split(ro, ".")
	if len(parts) != 3 || parts[2] != "" {
		t.Fatalf("request object %q is not an unsecured JWS (empty third segment)", ro)
	}
	hb, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var hdr map[string]any
	_ = json.Unmarshal(hb, &hdr)
	if hdr["alg"] != "none" {
		t.Errorf("header alg = %v, want none", hdr["alg"])
	}
	claims, err := decodeJWTPayload(ro)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"state": "st-1", "nonce": "no-1", "client_id": "cid-1", "iss": "cid-1", "aud": "https://issuer", "redirect_uri": "https://rp/cb"} {
		if claims[k] != want {
			t.Errorf("claim %s = %v, want %q", k, claims[k], want)
		}
	}
	// claims is a JSON object inside a request object, not the string the query carries.
	if _, ok := claims["claims"].(map[string]any); !ok {
		t.Errorf("claims member = %T, want an object", claims["claims"])
	}
}

func TestRequestObjectURLCarriesOnlyTheRequiredParams(t *testing.T) {
	params := url.Values{"response_type": {"code"}, "client_id": {"c"}, "scope": {"openid"}, "redirect_uri": {"https://rp/cb"}, "state": {"s"}, "nonce": {"n"}}
	u, err := url.Parse(requestObjectURL("https://op/authorize", params, "ro"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("request") != "ro" || q.Get("client_id") != "c" || q.Get("scope") != "openid" {
		t.Errorf("query = %v", q)
	}
	// state and nonce travel only in the object, so their echo proves the object was read.
	if q.Has("state") || q.Has("nonce") {
		t.Errorf("state/nonce leaked onto the query: %v", q)
	}
}

func TestRefusedRequestObject(t *testing.T) {
	for _, tc := range []struct {
		fr   esignet.FlowResult
		want bool
	}{
		{esignet.FlowResult{RedirectURI: "https://rp/cb?error=request_not_supported&state=s"}, true},
		{esignet.FlowResult{AuthorizeErrorCode: "request_not_supported"}, true},
		{esignet.FlowResult{RedirectURI: "https://rp/cb?error=invalid_request"}, false},
		{esignet.FlowResult{RedirectURI: "https://rp/cb?code=c"}, false},
		{esignet.FlowResult{}, false},
	} {
		if got := refusedRequestObject(tc.fr); got != tc.want {
			t.Errorf("refusedRequestObject(%+v) = %v, want %v", tc.fr, got, tc.want)
		}
	}
}

// jwksServer publishes one RSA key, as discovery's jwks_uri would.
func jwksServer(t *testing.T, jwk map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{jwk}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestIDTokenAssertions(t *testing.T) {
	priv, err := generateRSA()
	if err != nil {
		t.Fatal(err)
	}
	other, err := generateRSA()
	if err != nil {
		t.Fatal(err)
	}
	srv := jwksServer(t, publicJWK(priv, "op-1"))
	r := &Runner{Issuer: "https://issuer", JWKSURI: srv.URL}
	now := time.Now()
	good := func() map[string]any {
		return map[string]any{
			"iss": "https://issuer", "aud": "cid-1", "sub": "sub-1",
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": "no-1",
		}
	}

	for _, tc := range []struct {
		name     string
		mutate   func(map[string]any)
		otherKey bool
		wantFail string // the one failing field, or "" for all passing
	}{
		{name: "valid token passes every check"},
		{name: "aud as an array containing the client", mutate: func(c map[string]any) { c["aud"] = []string{"other", "cid-1"} }},
		{name: "wrong issuer", mutate: func(c map[string]any) { c["iss"] = "https://evil" }, wantFail: "id_token iss"},
		{name: "wrong audience", mutate: func(c map[string]any) { c["aud"] = "someone-else" }, wantFail: "id_token aud"},
		{name: "expired", mutate: func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() }, wantFail: "id_token exp"},
		{name: "issued in the future", mutate: func(c map[string]any) { c["iat"] = now.Add(time.Hour).Unix() }, wantFail: "id_token iat"},
		{name: "no subject", mutate: func(c map[string]any) { delete(c, "sub") }, wantFail: "id_token sub"},
		{name: "signed by a key not in the JWKS", otherKey: true, wantFail: "id_token signature"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := good()
			if tc.mutate != nil {
				tc.mutate(claims)
			}
			key := priv
			if tc.otherKey {
				key = other
			}
			tok, err := signRS256(key, "op-1", claims)
			if err != nil {
				t.Fatal(err)
			}
			got := r.idTokenAssertions(context.Background(), tok, "cid-1", now)
			var failed []string
			for _, a := range got {
				if !a.Passed {
					failed = append(failed, a.Field)
				}
			}
			switch {
			case tc.wantFail == "" && len(failed) > 0:
				t.Errorf("failed checks %v on a valid token: %+v", failed, got)
			case tc.wantFail != "" && (len(failed) != 1 || failed[0] != tc.wantFail):
				t.Errorf("failed checks = %v, want exactly [%s]", failed, tc.wantFail)
			}
		})
	}
}

func TestIDTokenAssertionsWithoutJWKSFailTheSignatureCheck(t *testing.T) {
	priv, _ := generateRSA()
	tok, _ := signRS256(priv, "k", map[string]any{"aud": "c", "sub": "s", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()})
	got := (&Runner{}).idTokenAssertions(context.Background(), tok, "c", time.Now())
	if got[0].Field != "id_token signature" || got[0].Passed {
		t.Errorf("first assertion = %+v, want a failed signature check", got[0])
	}
}

func TestSubMatchAssertion(t *testing.T) {
	if a := subMatchAssertion("s1", map[string]any{"sub": "s1"}); !a.Passed {
		t.Errorf("matching sub failed: %+v", a)
	}
	if a := subMatchAssertion("s1", map[string]any{"sub": "s2"}); a.Passed {
		t.Errorf("different sub passed: %+v", a)
	}
	if a := subMatchAssertion("s1", map[string]any{}); a.Passed {
		t.Errorf("absent sub passed: %+v", a)
	}
}

func TestRedeemAgain(t *testing.T) {
	priv, _ := generateRSA()
	cl := &testClient{priv: priv, kid: "k1", clientID: "cid-1"}

	for _, tc := range []struct {
		name     string
		status   int
		body     string
		wantPass bool
	}{
		{"refused with invalid_grant", http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid authorization code"}`, true},
		{"wrongly accepted", http.StatusOK, `{"access_token":"at-2","token_type":"Bearer"}`, false},
		{"refused with the wrong error", http.StatusBadRequest, `{"error":"invalid_request"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var form url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				body, _ := io.ReadAll(req.Body)
				form, _ = url.ParseQuery(string(body))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			r := &Runner{Issuer: "https://issuer", TokenEndpoint: srv.URL}
			var calls []result.HTTPCall
			got := r.redeemAgain(context.Background(), &calls, cl, "code-1", "https://rp/cb", "ver-1", nil, 0)

			allPassed := len(got) > 0
			for _, a := range got {
				allPassed = allPassed && a.Passed
			}
			if allPassed != tc.wantPass {
				t.Errorf("assertions = %+v, want all passed = %v", got, tc.wantPass)
			}
			if form.Get("code") != "code-1" || form.Get("code_verifier") != "ver-1" || form.Get("client_assertion") == "" {
				t.Errorf("second redemption form = %v", form)
			}
		})
	}
}

func TestRedeemAgainStopsWaitingWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	priv, _ := generateRSA()
	got := (&Runner{}).redeemAgain(ctx, &[]result.HTTPCall{}, &testClient{priv: priv}, "c", "r", "", nil, time.Hour)
	if len(got) != 1 || got[0].Passed {
		t.Errorf("assertions = %+v, want one failure for the abandoned wait", got)
	}
}

func TestCallUserinfoPresentsTheTokenAsAsked(t *testing.T) {
	type seen struct{ method, auth, body string }
	var last seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		last = seen{req.Method, req.Header.Get("Authorization"), string(body)}
		_, _ = io.WriteString(w, `{"sub":"s"}`)
	}))
	defer srv.Close()
	r := &Runner{UserinfoEndpoint: srv.URL}
	headers := map[string]string{"Authorization": "Bearer at-1"}

	for _, tc := range []struct {
		method string
		want   seen
	}{
		{userinfoGet, seen{http.MethodGet, "Bearer at-1", ""}},
		{userinfoPostHeader, seen{http.MethodPost, "Bearer at-1", ""}},
		{userinfoPostBody, seen{http.MethodPost, "", "access_token=at-1"}},
	} {
		if _, _, err := r.callUserinfo(context.Background(), &[]result.HTTPCall{}, tc.method, headers, nil, "at-1"); err != nil {
			t.Fatalf("%s: %v", tc.method, err)
		}
		if last != tc.want {
			t.Errorf("%s: request = %+v, want %+v", tc.method, last, tc.want)
		}
	}
	// The caller's header map is reused for the token call; adding Content-Type for the POST must not leak back into it.
	if _, ok := headers["Content-Type"]; ok {
		t.Error("callUserinfo modified the caller's headers")
	}
}

// promptNoneOP answers authorize with a code for a browser holding its session cookie and with login_required otherwise, and issues tokens for any code.
func promptNoneOP(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/authorize":
			q := req.URL.Query()
			redirect := q.Get("redirect_uri") + "?state=" + url.QueryEscape(q.Get("state"))
			if q.Get("prompt") == "none" {
				if _, err := req.Cookie("op-session"); err != nil {
					http.Redirect(w, req, redirect+"&error=login_required", http.StatusFound)
					return
				}
			}
			http.SetCookie(w, &http.Cookie{Name: "op-session", Value: "1", Path: "/"})
			http.Redirect(w, req, redirect+"&code=code-"+q.Get("prompt"), http.StatusFound)
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"at","token_type":"Bearer"}`)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPromptNoneFollowupUsesTheLoggedInSession(t *testing.T) {
	srv := promptNoneOP(t)
	priv, _ := generateRSA()
	cl := &testClient{priv: priv, kid: "k1", clientID: "cid-1"}
	r := &Runner{Base: srv.URL, AuthEndpoint: srv.URL + "/authorize", TokenEndpoint: srv.URL + "/token", Issuer: srv.URL}
	first := url.Values{"response_type": {"code"}, "client_id": {"cid-1"}, "scope": {"openid"}, "redirect_uri": {srv.URL + "/cb"}, "state": {"st-0"}}

	driver := esignet.New(nil, nil, false, 5*time.Second)
	if fr := driver.Run(context.Background(), srv.URL, r.AuthEndpoint+"?"+first.Encode()); !fr.OK() {
		t.Fatalf("first run: %+v", fr)
	}
	var calls []result.HTTPCall
	got := r.promptNoneFollowup(context.Background(), &calls, driver, cl, srv.URL+"/cb", first, true)
	for _, a := range got {
		if !a.Passed {
			t.Errorf("failed: %+v", a)
		}
	}
	if len(got) < 2 {
		t.Errorf("assertions = %+v, want the code and token checks", got)
	}
}

func TestPromptNoneFollowupReportsLoginRequired(t *testing.T) {
	srv := promptNoneOP(t)
	priv, _ := generateRSA()
	cl := &testClient{priv: priv, kid: "k1", clientID: "cid-1"}
	r := &Runner{Base: srv.URL, AuthEndpoint: srv.URL + "/authorize", TokenEndpoint: srv.URL + "/token"}
	first := url.Values{"response_type": {"code"}, "client_id": {"cid-1"}, "redirect_uri": {srv.URL + "/cb"}}

	// A driver that never ran has no session, as on a provider that keeps none.
	other := esignet.New(nil, nil, false, 5*time.Second)
	_ = other.Run(context.Background(), srv.URL, srv.URL+"/nowhere")
	got := r.promptNoneFollowup(context.Background(), &[]result.HTTPCall{}, other, cl, srv.URL+"/cb", first, false)
	if len(got) != 1 || got[0].Passed || !strings.Contains(got[0].Actual, "login_required") {
		t.Errorf("assertions = %+v, want one failure naming login_required", got)
	}
}
