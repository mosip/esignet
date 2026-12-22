/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mosip/esignet/api-test/internal/esignet"
	"github.com/mosip/esignet/api-test/internal/result"
)

// The OpenID Connect behaviours behind the oidcc-test-plan modules that are driven here rather than by the conformance suite (mosip/esignet#2923).

// errRequestNotSupported is the refusal OIDC Core 6.1 lets a provider give for a request object it does not support; for a request-object scenario it is a passing outcome.
var errRequestNotSupported = errors.New("authorize refused the request object with request_not_supported")

// iatSkew is how far in the future an id_token iat may be before it counts as issued from the future rather than clock drift.
const iatSkew = 60 * time.Second

// unsignedRequestObject renders every authorization parameter as an alg=none request object (OIDC Core 6.1); claims travels as a JSON object, not as the string the query carries.
func unsignedRequestObject(params url.Values, clientID, issuer string) (string, error) {
	claims := map[string]any{"iss": clientID}
	if issuer != "" {
		claims["aud"] = issuer
	}
	for k := range params {
		v := params.Get(k)
		if k == "claims" {
			var obj any
			if err := json.Unmarshal([]byte(v), &obj); err != nil {
				return "", fmt.Errorf("request object: claims parameter is not JSON: %w", err)
			}
			claims[k] = obj
			continue
		}
		claims[k] = v
	}
	h, err := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	p, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	// An unsecured JWS has an empty signature segment, but keeps the trailing dot (RFC 7519 s6.1).
	return b64(h) + "." + b64(p) + ".", nil
}

// requestObjectURL is the authorize URL for a request-object flow: the parameters OAuth requires on the query, plus the object holding all of them.
func requestObjectURL(authEndpoint string, params url.Values, requestObject string) string {
	q := url.Values{"request": {requestObject}}
	for _, k := range []string{"client_id", "response_type", "scope", "redirect_uri"} {
		if v := params.Get(k); v != "" {
			q.Set(k, v)
		}
	}
	return authEndpoint + "?" + q.Encode()
}

// refusedRequestObject reports whether authorize refused a request object as unsupported, by redirect or on eSignet's error page.
func refusedRequestObject(fr esignet.FlowResult) bool {
	const code = "request_not_supported"
	if fr.AuthorizeErrorCode == code {
		return true
	}
	u, err := url.Parse(fr.RedirectURI)
	return err == nil && fr.RedirectURI != "" && u.Query().Get("error") == code
}

// codeGrantForm is the token request for an authorization code, with a fresh client assertion each time so a repeat call is never refused for a replayed jti.
func (r *Runner) codeGrantForm(cl *testClient, code, redirectURI, verifier string) (url.Values, error) {
	aud := r.Issuer
	if aud == "" {
		aud = r.TokenEndpoint
	}
	assertion, err := clientAssertion(cl.priv, cl.kid, cl.clientID, aud)
	if err != nil {
		return nil, fmt.Errorf("client assertion: %w", err)
	}
	form := url.Values{
		"grant_type":            {"authorization_code"},
		"code":                  {code},
		"redirect_uri":          {redirectURI},
		"client_id":             {cl.clientID},
		"client_assertion_type": {clientAssertionTypeJWTBearer},
		"client_assertion":      {assertion},
	}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	return form, nil
}

// tokenResponse is the part of a token endpoint answer the harness reads.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

// redeemAgain waits, then presents an already redeemed code a second time; RFC 6749 s4.1.2 requires the server to refuse it, and s5.2 names the error invalid_grant.
func (r *Runner) redeemAgain(ctx context.Context, calls *[]result.HTTPCall, cl *testClient, code, redirectURI, verifier string, signer *dpopSigner, delay time.Duration) []result.Assertion {
	field := "code reuse"
	if delay > 0 {
		field = fmt.Sprintf("code reuse after %s", delay)
		select {
		case <-ctx.Done():
			return []result.Assertion{{Field: field, Expected: "second redemption refused", Actual: "not attempted: " + ctx.Err().Error()}}
		case <-time.After(delay):
		}
	}
	form, err := r.codeGrantForm(cl, code, redirectURI, verifier)
	if err != nil {
		return []result.Assertion{{Field: field, Expected: "second redemption refused", Actual: "not attempted: " + err.Error()}}
	}
	status, rb, err := r.postWithDPoP(ctx, calls, "token (code reuse)", r.TokenEndpoint, form.Encode(), signer, "")
	if err != nil {
		return []result.Assertion{{Field: field, Expected: "second redemption refused", Actual: "token request failed: " + err.Error()}}
	}
	var tok tokenResponse
	_ = json.Unmarshal(rb, &tok)
	return []result.Assertion{
		{Field: field + ": HTTP status", Expected: "400", Actual: strconv.Itoa(status), Passed: status == http.StatusBadRequest},
		{Field: field + ": error", Expected: "invalid_grant", Actual: firstNonEmpty(tok.Error, "(absent)"), Passed: tok.Error == "invalid_grant"},
		{Field: field + ": access_token", Expected: "(absent)", Actual: presence(tok.AccessToken), Passed: tok.AccessToken == ""},
	}
}

// idTokenAssertions applies the ID token validation of OIDC Core 3.1.3.7 that a relying party owes every token it accepts: signature, issuer, audience, expiry, issue time and subject.
func (r *Runner) idTokenAssertions(ctx context.Context, idToken, clientID string, now time.Time) []result.Assertion {
	payload, err := decodeJWTPayload(idToken)
	if err != nil {
		return []result.Assertion{{Field: "id_token", Expected: "a decodable JWT", Actual: err.Error()}}
	}
	var out []result.Assertion

	sig := result.Assertion{Field: "id_token signature", Expected: "verified against JWKS"}
	if r.JWKSURI == "" {
		sig.Actual = "not verified: no jwks_uri in discovery"
	} else if verr := verifyJWS(ctx, idToken, r.JWKSURI, r.TLSVerify); verr != nil {
		sig.Actual = "verification failed: " + verr.Error()
	} else {
		sig.Actual, sig.Passed = "verified against JWKS", true
	}
	out = append(out, sig)

	if r.Issuer != "" {
		iss, _ := payload["iss"].(string)
		out = append(out, result.Assertion{Field: "id_token iss", Expected: r.Issuer, Actual: firstNonEmpty(iss, "(absent)"), Passed: iss == r.Issuer})
	}

	aud := audiences(payload["aud"])
	out = append(out, result.Assertion{
		Field: "id_token aud", Expected: "contains " + clientID,
		Actual: firstNonEmpty(strings.Join(aud, " "), "(absent)"), Passed: slices.Contains(aud, clientID),
	})

	exp, hasExp := numericDate(payload["exp"])
	out = append(out, result.Assertion{
		Field: "id_token exp", Expected: "in the future",
		Actual: dateWord(exp, hasExp), Passed: hasExp && exp.After(now),
	})

	iat, hasIat := numericDate(payload["iat"])
	out = append(out, result.Assertion{
		Field: "id_token iat", Expected: "present and not in the future",
		Actual: dateWord(iat, hasIat), Passed: hasIat && !iat.After(now.Add(iatSkew)),
	})

	sub, _ := payload["sub"].(string)
	out = append(out, result.Assertion{Field: "id_token sub", Expected: "present", Actual: firstNonEmpty(sub, "(absent)"), Passed: sub != ""})
	return out
}

// subMatchAssertion is OIDC Core 5.3.2: the userinfo sub must equal the ID token's, or the claims may belong to someone else.
func subMatchAssertion(idTokenSub string, claims map[string]any) result.Assertion {
	got, _ := claims["sub"].(string)
	return result.Assertion{
		Field: "userinfo sub matches id_token sub", Expected: idTokenSub,
		Actual: firstNonEmpty(got, "(absent)"), Passed: got != "" && got == idTokenSub,
	}
}

// audiences reads an aud claim, which RFC 7519 s4.1.3 allows as a string or an array of strings.
func audiences(v any) []string {
	switch a := v.(type) {
	case string:
		return []string{a}
	case []any:
		var out []string
		for _, x := range a {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// numericDate reads a JWT NumericDate (seconds since the epoch).
func numericDate(v any) (time.Time, bool) {
	f, ok := v.(float64)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(int64(f), 0), true
}

func dateWord(t time.Time, ok bool) string {
	if !ok {
		return "(absent)"
	}
	return t.UTC().Format(time.RFC3339)
}

func presence(s string) string {
	if s == "" {
		return "(absent)"
	}
	return "(present)"
}

// callUserinfo presents the access token in the way the plan asks for; a DPoP signer applies only to the header forms.
func (r *Runner) callUserinfo(ctx context.Context, calls *[]result.HTTPCall, method string, headers map[string]string, signer *dpopSigner, accessToken string) (int, []byte, error) {
	switch method {
	case userinfoPostHeader:
		h := maps.Clone(headers)
		h["Content-Type"] = "application/x-www-form-urlencoded"
		return r.sendWithDPoP(ctx, calls, "userinfo (POST)", http.MethodPost, r.UserinfoEndpoint, h, "", signer, accessToken)
	case userinfoPostBody:
		// RFC 6750 s2.2: the token is the only credential, carried in the body, so there is no Authorization header at all.
		body := url.Values{"access_token": {accessToken}}.Encode()
		return r.do(ctx, calls, "userinfo (POST body)", http.MethodPost, r.UserinfoEndpoint,
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, body)
	default:
		return r.getWithDPoP(ctx, calls, "userinfo", r.UserinfoEndpoint, headers, signer, accessToken)
	}
}

// promptNoneFollowup sends a second authorization with prompt=none in the browser session that has just logged in, and redeems the code it must return (OIDC Core 3.1.2.1).
func (r *Runner) promptNoneFollowup(ctx context.Context, calls *[]result.HTTPCall, driver *esignet.Driver, cl *testClient, redirectURI string, first url.Values, usePKCE bool) []result.Assertion {
	const field = "prompt=none follow-up"
	verifier, challenge := pkce()
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	state, nonce := "st-"+stamp, "no-"+stamp

	q := url.Values{}
	maps.Copy(q, first)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("prompt", "none")
	if usePKCE {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	} else {
		verifier = ""
	}

	fr := driver.RunInSameSession(ctx, r.Base, r.AuthEndpoint+"?"+q.Encode())
	*calls = append(*calls, fr.Calls...)
	// The driver logs in whenever it is shown the login page; with prompt=none the server must never show it, so reaching it is a failure however the flow then ends.
	if fr.LoginReached {
		return []result.Assertion{{Field: field, Expected: "code issued without a login", Actual: "the server asked for a login again"}}
	}
	if !fr.OK() {
		return []result.Assertion{{Field: field, Expected: "code issued without a login", Actual: firstNonEmpty(fr.Error, "no redirect")}}
	}
	code, err := codeFromRedirect(fr.RedirectURI, state)
	if err != nil {
		return []result.Assertion{{Field: field, Expected: "code issued without a login", Actual: err.Error()}}
	}
	out := []result.Assertion{{Field: field, Expected: "code issued without a login", Actual: "code issued", Passed: true}}

	form, err := r.codeGrantForm(cl, code, redirectURI, verifier)
	if err != nil {
		return append(out, result.Assertion{Field: field + ": token", Expected: "access_token issued", Actual: err.Error()})
	}
	status, rb, err := r.postWithDPoP(ctx, calls, "token (prompt=none)", r.TokenEndpoint, form.Encode(), nil, "")
	if err != nil {
		return append(out, result.Assertion{Field: field + ": token", Expected: "access_token issued", Actual: err.Error()})
	}
	var tok tokenResponse
	_ = json.Unmarshal(rb, &tok)
	if tok.AccessToken == "" {
		return append(out, result.Assertion{
			Field: field + ": token", Expected: "access_token issued",
			Actual: fmt.Sprintf("HTTP %d: %s", status, firstNonEmpty(tok.Error+" "+tok.ErrorDesc, snippet(rb))),
		})
	}
	out = append(out, result.Assertion{Field: field + ": token", Expected: "access_token issued", Actual: "issued", Passed: true})
	if tok.IDToken != "" {
		got := ""
		if payload, derr := decodeJWTPayload(tok.IDToken); derr == nil {
			got, _ = payload["nonce"].(string)
		}
		out = append(out, result.Assertion{Field: field + ": id_token nonce echo", Expected: nonce, Actual: firstNonEmpty(got, "(absent)"), Passed: got == nonce})
	}
	return out
}
