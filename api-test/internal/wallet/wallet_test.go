package wallet

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mosip/esignet/api-test/internal/result"
)

// RFC 7518 Appendix C: ECDH-ES key agreement for A128GCM with apu "Alice" and apv "Bob".
func TestConcatKDFKnownAnswer(t *testing.T) {
	z := []byte{158, 86, 217, 29, 129, 113, 53, 211, 114, 131, 66, 131, 191, 132, 38, 156,
		251, 49, 110, 163, 218, 128, 106, 72, 246, 218, 167, 121, 140, 254, 144, 196}
	got := b64(concatKDF(z, "A128GCM", 16, []byte("Alice"), []byte("Bob")))
	if want := "VqqN6vgjbSBcIijNcacQGg"; got != want {
		t.Fatalf("concatKDF = %s, want %s", got, want)
	}
}

func TestEncryptECDHESRoundTrip(t *testing.T) {
	for _, enc := range []string{"A128GCM", "A192GCM", "A256GCM"} {
		priv, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := encryptECDHES(priv.PublicKey(), "kid-1", enc, []byte(`{"vp_token":{}}`))
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		if parts := strings.Split(tok, "."); len(parts) != 5 || parts[1] != "" {
			t.Fatalf("%s: want 5 segments with an empty encrypted key, got %q", enc, tok)
		}
		got, err := decryptECDHES(priv, tok)
		if err != nil {
			t.Fatalf("%s: decrypt: %v", enc, err)
		}
		if string(got) != `{"vp_token":{}}` {
			t.Fatalf("%s: round trip got %q", enc, got)
		}
	}
	if _, err := encryptECDHES(nil, "", "A128CBC-HS256", nil); err == nil {
		t.Fatal("non-GCM enc accepted")
	}
}

func TestParseDeepLink(t *testing.T) {
	dl, err := ParseDeepLink("openid4vp://?client_id=v1&request_uri=https%3A%2F%2Fx%2Fopenid4vp%2Frequest%3Fstate%3Ds")
	if err != nil {
		t.Fatal(err)
	}
	if dl.ClientID != "v1" || dl.RequestURI != "https://x/openid4vp/request?state=s" || dl.RequestURIMethod != "get" {
		t.Fatalf("got %+v", dl)
	}
	dl, err = ParseDeepLink("openid4vp://?client_id=v1&request_uri=https%3A%2F%2Fx&request_uri_method=POST")
	if err != nil || dl.RequestURIMethod != "post" {
		t.Fatalf("post link: %+v, %v", dl, err)
	}
	for _, bad := range []string{"openid4vp://?client_id=v1", "openid4vp://?request_uri=https%3A%2F%2Fx&request_uri_method=put"} {
		if _, err := ParseDeepLink(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestResponseCodeHelpers(t *testing.T) {
	if got := ResponseCodeFromRedirect("https://e/user-code?state=s#response_code=abc%2Bd"); got != "abc+d" {
		t.Errorf("ResponseCodeFromRedirect = %q", got)
	}
	if got := ResponseCodeFromRedirect("https://e/user-code?state=s"); got != "" {
		t.Errorf("no fragment gave %q", got)
	}
	got, err := responseCodeEndpoint("https://e/v1/esignet/openid4vp/response?state=s")
	if err != nil || got != "https://e/v1/esignet/openid4vp/response-code" {
		t.Errorf("responseCodeEndpoint = %q, %v", got, err)
	}
}

// identity is the test holder: the claims the wallet can put in a credential.
var identity = map[string]any{
	"uin":         "8267411571",
	"given_name":  "Jane",
	"family_name": "Doe",
	"address":     map[string]any{"locality": "Springfield", "country": "XX"},
}

func TestPresentHappyPath(t *testing.T) {
	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)

	req, err := w.FetchRequest(context.Background(), v.deepLink())
	if err != nil {
		t.Fatalf("FetchRequest: %v", err)
	}
	if !req.SignatureVerified {
		t.Error("request object signature not verified")
	}
	pres, err := w.Present(context.Background(), req, identity, Faults{})
	if err != nil {
		t.Fatalf("Present: %v", err)
	}
	if v.lastErr != nil {
		t.Fatalf("verifier rejected: %v", v.lastErr)
	}
	sort.Strings(pres.Disclosed)
	if want := []string{"address", "address.locality", "uin"}; !slices.Equal(pres.Disclosed, want) {
		t.Errorf("disclosed %v, want %v (only what was requested, plus the enclosing object)", pres.Disclosed, want)
	}
	if v.verified["uin"] != "8267411571" {
		t.Errorf("verifier saw uin %v", v.verified["uin"])
	}
	if pres.ResponseCode == "" {
		t.Fatalf("no response_code in redirect %q", pres.RedirectURI)
	}

	// Same device: the login browser's binding completes the request.
	ex, err := w.ExchangeResponseCode(context.Background(), req, pres.ResponseCode, v.binding)
	if err != nil {
		t.Fatalf("ExchangeResponseCode: %v", err)
	}
	if !ex.Completed || ex.UserCode != "" {
		t.Errorf("same-device exchange = %+v, want completed", ex)
	}
}

func TestPresentCrossDeviceIssuesUserCode(t *testing.T) {
	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)
	req, err := w.FetchRequest(context.Background(), v.deepLink())
	if err != nil {
		t.Fatal(err)
	}
	pres, err := w.Present(context.Background(), req, identity, Faults{})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := w.ExchangeResponseCode(context.Background(), req, pres.ResponseCode, "")
	if err != nil {
		t.Fatal(err)
	}
	if ex.Completed || ex.UserCode == "" || ex.ExpiresIn <= 0 {
		t.Errorf("cross-device exchange = %+v, want a user code", ex)
	}
	// The response code is single-use.
	_, err = w.ExchangeResponseCode(context.Background(), req, pres.ResponseCode, v.binding)
	var se *ServerError
	if !errors.As(err, &se) || se.Code != "EUDI-1005" {
		t.Errorf("reused response code: %v, want EUDI-1005", err)
	}
}

func TestPresentFaultsAreRejected(t *testing.T) {
	cases := []struct {
		name   string
		faults Faults
		reason string // substring of the fake verifier's rejection
	}{
		{"wrong nonce", Faults{WrongNonce: true}, "nonce"},
		{"wrong audience", Faults{WrongAudience: true}, "aud"},
		{"no key binding", Faults{NoKeyBinding: true}, "key binding"},
		{"stale key binding", Faults{StaleKeyBinding: 2 * time.Hour}, "iat"},
		{"bad issuer signature", Faults{BadIssuerSignature: true}, "issuer signature"},
		{"bad key-binding signature", Faults{BadKeyBindingSignature: true}, "key-binding signature"},
		{"wrong vct", Faults{WrongVCT: "urn:other"}, "vct"},
		{"unrequested disclosure", Faults{ExtraDisclosures: []string{"given_name"}}, "unrequested"},
		{"missing requested claim", Faults{OmitClaims: []string{"uin"}}, "missing claim"},
		{"wrong credential id", Faults{WrongCredentialID: true}, "no presentation"},
		{"wrong state", Faults{WrongState: true}, "state"},
		{"unencrypted", Faults{Unencrypted: true}, "encrypted"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := newFakeVerifier(t, fakeOptions{})
			w := newTestWallet(t)
			req, err := w.FetchRequest(context.Background(), v.deepLink())
			if err != nil {
				t.Fatal(err)
			}
			_, err = w.Present(context.Background(), req, identity, tc.faults)
			var se *ServerError
			if !errors.As(err, &se) || se.Status != http.StatusBadRequest {
				t.Fatalf("Present = %v, want a 400 from the verifier", err)
			}
			if v.lastErr == nil || !strings.Contains(v.lastErr.Error(), tc.reason) {
				t.Fatalf("verifier rejected with %v, want it to mention %q", v.lastErr, tc.reason)
			}
		})
	}
}

func TestDecline(t *testing.T) {
	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)
	req, err := w.FetchRequest(context.Background(), v.deepLink())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Decline(context.Background(), req, "access_denied", "user said no"); err != nil {
		t.Fatal(err)
	}
	if v.declined != "access_denied" {
		t.Errorf("verifier saw error %q", v.declined)
	}
}

func TestFetchRequestPostEchoesWalletNonce(t *testing.T) {
	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)
	dl := v.deepLink()
	dl.RequestURIMethod = "post"
	req, err := w.FetchRequest(context.Background(), dl)
	if err != nil {
		t.Fatal(err)
	}
	if req.WalletNonce == "" || v.walletNonce != req.WalletNonce {
		t.Errorf("wallet_nonce sent %q, verifier saw %q", req.WalletNonce, v.walletNonce)
	}

	v = newFakeVerifier(t, fakeOptions{dropWalletNonce: true})
	dl = v.deepLink()
	dl.RequestURIMethod = "post"
	if _, err := w.FetchRequest(context.Background(), dl); err == nil || !strings.Contains(err.Error(), "wallet_nonce") {
		t.Errorf("request object without the echoed wallet_nonce: %v", err)
	}
}

func TestFetchRequestChecks(t *testing.T) {
	cases := []struct {
		name string
		opts fakeOptions
		want string
	}{
		{"bad signature", fakeOptions{badRequestSignature: true}, "signature"},
		{"wrong typ", fakeOptions{requestTyp: "JWT"}, "typ"},
		{"expired", fakeOptions{requestExpired: true}, "expired"},
		{"no encryption key", fakeOptions{noEncKey: true}, "encryption key"},
		{"unknown state", fakeOptions{unknownState: true}, "EUDI-1002"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := newFakeVerifier(t, tc.opts)
			w := newTestWallet(t)
			if _, err := w.FetchRequest(context.Background(), v.deepLink()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("FetchRequest = %v, want an error mentioning %q", err, tc.want)
			}
		})
	}

	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)
	dl := v.deepLink()
	dl.ClientID = "someone-else"
	if _, err := w.FetchRequest(context.Background(), dl); err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Errorf("client_id mismatch: %v", err)
	}
}

func TestRecordsCalls(t *testing.T) {
	v := newFakeVerifier(t, fakeOptions{})
	w := newTestWallet(t)
	var calls []result.HTTPCall
	w.Record = func(c result.HTTPCall) { calls = append(calls, c) }
	req, err := w.FetchRequest(context.Background(), v.deepLink())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Present(context.Background(), req, identity, Faults{}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].Label != "wallet: GET request object" || calls[1].Status != http.StatusOK {
		t.Fatalf("recorded %+v", calls)
	}
}

func newTestWallet(t *testing.T) *Wallet {
	t.Helper()
	iss, err := NewSelfSignedIssuer("https://issuer.api-test.example")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(iss.CertificatePEM(), "BEGIN CERTIFICATE") {
		t.Fatal("issuer certificate PEM is empty")
	}
	w, err := New(http.DefaultClient, iss)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// fakeVerifier is an OpenID4VP verifier that applies the checks eSignet's engine applies, so the
// wallet's output is checked against the protocol rather than against itself.
type fakeOptions struct {
	badRequestSignature bool
	requestTyp          string
	requestExpired      bool
	noEncKey            bool
	unknownState        bool
	dropWalletNonce     bool
}

type fakeVerifier struct {
	t    *testing.T
	opts fakeOptions
	srv  *httptest.Server

	clientID string
	state    string
	nonce    string
	binding  string
	signKey  *ecdsa.PrivateKey
	certDER  []byte
	encKey   *ecdh.PrivateKey
	dcql     map[string]any

	mu           sync.Mutex
	lastErr      error
	verified     map[string]any
	declined     string
	walletNonce  string
	responseCode string
}

func newFakeVerifier(t *testing.T, opts fakeOptions) *fakeVerifier {
	t.Helper()
	v := &fakeVerifier{t: t, opts: opts, clientID: "x509_san_dns:verifier.example", state: "st-" + randStr(),
		nonce: "n-" + randStr(), binding: "b-" + randStr()}
	var err error
	if v.signKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "verifier"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"verifier.example"}}
	if v.certDER, err = x509.CreateCertificate(rand.Reader, tmpl, tmpl, &v.signKey.PublicKey, v.signKey); err != nil {
		t.Fatal(err)
	}
	if v.encKey, err = ecdh.P256().GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	v.dcql = map[string]any{"credentials": []any{map[string]any{
		"id": "identity_credential", "format": "dc+sd-jwt",
		"meta":   map[string]any{"vct_values": []any{"https://example.com/credentials/Identity"}},
		"claims": []any{map[string]any{"path": []any{"uin"}}, map[string]any{"path": []any{"address", "locality"}}},
	}}}

	mux := http.NewServeMux()
	mux.HandleFunc("/openid4vp/request", v.handleRequest)
	mux.HandleFunc("POST /openid4vp/response", v.handleResponse)
	mux.HandleFunc("POST /openid4vp/response-code", v.handleResponseCode)
	v.srv = httptest.NewServer(mux)
	t.Cleanup(v.srv.Close)
	return v
}

func randStr() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return b64(b)
}

func (v *fakeVerifier) deepLink() DeepLink {
	return DeepLink{ClientID: v.clientID, RequestURI: v.srv.URL + "/openid4vp/request?state=" + url.QueryEscape(v.state),
		RequestURIMethod: "get"}
}

func writeErr(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"code":%q,"message":{"key":"k","defaultValue":"d"},"description":{"key":"k","defaultValue":"d"}}`, code)
}

func (v *fakeVerifier) handleRequest(w http.ResponseWriter, r *http.Request) {
	if v.opts.unknownState || r.URL.Query().Get("state") != v.state {
		writeErr(w, http.StatusNotFound, "EUDI-1002")
		return
	}
	claims := map[string]any{
		"iss": v.clientID, "client_id": v.clientID, "response_type": "vp_token", "response_mode": "direct_post.jwt",
		"response_uri": v.srv.URL + "/openid4vp/response?state=" + url.QueryEscape(v.state),
		"nonce":        v.nonce, "state": v.state, "iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
		"dcql_query": v.dcql,
	}
	if v.opts.requestExpired {
		claims["exp"] = time.Now().Add(-time.Minute).Unix()
	}
	md := map[string]any{"encrypted_response_enc_values_supported": []any{"A128GCM"}}
	if !v.opts.noEncKey {
		jwk, _ := ecdhPublicJWK(v.encKey.PublicKey())
		jwk["use"], jwk["alg"], jwk["kid"] = "enc", "ECDH-ES", "enc-1"
		md["jwks"] = map[string]any{"keys": []any{jwk}}
	}
	claims["client_metadata"] = md
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			writeErr(w, http.StatusBadRequest, "EUDI-1001")
			return
		}
		v.walletNonce = r.PostForm.Get("wallet_nonce")
		if !v.opts.dropWalletNonce {
			claims["wallet_nonce"] = v.walletNonce
		}
	}
	typ := "oauth-authz-req+jwt"
	if v.opts.requestTyp != "" {
		typ = v.opts.requestTyp
	}
	jar, err := signES256(v.signKey, map[string]any{"typ": typ, "x5c": []string{base64.StdEncoding.EncodeToString(v.certDER)}}, claims)
	if err != nil {
		v.t.Fatal(err)
	}
	if v.opts.badRequestSignature {
		jar = corruptSignature(jar)
	}
	w.Header().Set("Content-Type", "application/oauth-authz-req+jwt")
	_, _ = w.Write([]byte(jar))
}

func (v *fakeVerifier) reject(w http.ResponseWriter, err error) {
	v.mu.Lock()
	v.lastErr = err
	v.mu.Unlock()
	writeErr(w, http.StatusBadRequest, "EUDI-1003")
}

func (v *fakeVerifier) handleResponse(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.FormValue("state") != v.state {
		writeErr(w, http.StatusBadRequest, "EUDI-1001")
		return
	}
	if e := r.FormValue("error"); e != "" {
		v.declined = e
		_, _ = w.Write([]byte(`{}`))
		return
	}
	if r.FormValue("vp_token") != "" || r.FormValue("response") == "" {
		v.reject(w, errors.New("direct_post.jwt requires an encrypted response"))
		return
	}
	plain, err := decryptECDHES(v.encKey, r.FormValue("response"))
	if err != nil {
		v.reject(w, fmt.Errorf("decrypt: %w", err))
		return
	}
	var body struct {
		State   string                     `json:"state"`
		VPToken map[string]json.RawMessage `json:"vp_token"`
	}
	if err := json.Unmarshal(plain, &body); err != nil {
		v.reject(w, err)
		return
	}
	if body.State != "" && body.State != v.state {
		v.reject(w, errors.New("state mismatch"))
		return
	}
	var list []string
	if err := json.Unmarshal(body.VPToken["identity_credential"], &list); err != nil || len(list) == 0 {
		v.reject(w, errors.New("no presentation for identity_credential"))
		return
	}
	claims, err := v.verifySDJWT(list[0])
	if err != nil {
		v.reject(w, err)
		return
	}
	v.mu.Lock()
	v.verified = claims
	v.responseCode = "rc-" + randStr()
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"redirect_uri": v.srv.URL + "/user-code?state=" + url.QueryEscape(v.state) + "#response_code=" + url.QueryEscape(v.responseCode),
	})
}

func (v *fakeVerifier) handleResponseCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		State        string `json:"state"`
		ResponseCode string `json:"response_code"`
		Binding      string `json:"binding"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.State != v.state {
		writeErr(w, http.StatusBadRequest, "EUDI-1001")
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if req.ResponseCode == "" || req.ResponseCode != v.responseCode {
		writeErr(w, http.StatusBadRequest, "EUDI-1005")
		return
	}
	v.responseCode = "" // single-use
	w.Header().Set("Content-Type", "application/json")
	if req.Binding == v.binding {
		_, _ = w.Write([]byte(`{"completed":true}`))
		return
	}
	_, _ = w.Write([]byte(`{"user_code":"482913","expires_in":120}`))
}

// verifySDJWT applies eSignet's dc+sd-jwt checks and returns the disclosed claims.
func (v *fakeVerifier) verifySDJWT(pres string) (map[string]any, error) {
	segs := strings.Split(pres, "~")
	if len(segs) < 2 {
		return nil, errors.New("not an SD-JWT")
	}
	issuerJWT, kbJWT, raws := segs[0], segs[len(segs)-1], segs[1:len(segs)-1]

	hdr, payload, err := decodeJWT(issuerJWT)
	if err != nil {
		return nil, err
	}
	if hdr["typ"] != "dc+sd-jwt" {
		return nil, fmt.Errorf("issuer typ %v", hdr["typ"])
	}
	x5c, _ := hdr["x5c"].([]any)
	if len(x5c) == 0 {
		return nil, errors.New("issuer JWT missing x5c")
	}
	der, _ := base64.StdEncoding.DecodeString(x5c[0].(string))
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	if err := verifyJWS(issuerJWT, leaf.PublicKey); err != nil {
		return nil, fmt.Errorf("issuer signature: %w", err)
	}
	if payload["iss"] == nil || payload["_sd_alg"] != "sha-256" {
		return nil, errors.New("issuer JWT missing iss or _sd_alg")
	}

	byDigest := map[string][]any{}
	for _, raw := range raws {
		j, err := b64Decode(raw)
		if err != nil {
			return nil, err
		}
		var arr []any
		if err := json.Unmarshal(j, &arr); err != nil || len(arr) != 3 {
			return nil, errors.New("bad disclosure")
		}
		sum := sha256.Sum256([]byte(raw))
		byDigest[b64(sum[:])] = arr
	}
	used := map[string]bool{}
	var disclosedPaths []string
	var resolve func(obj map[string]any, prefix string) map[string]any
	resolve = func(obj map[string]any, prefix string) map[string]any {
		out := map[string]any{}
		for k, val := range obj {
			if k == "_sd" {
				continue
			}
			out[k] = val
		}
		sd, _ := obj["_sd"].([]any)
		for _, d := range sd {
			arr, ok := byDigest[d.(string)]
			if !ok {
				continue
			}
			used[d.(string)] = true
			name := arr[1].(string)
			path := name
			if prefix != "" {
				path = prefix + "." + name
			}
			disclosedPaths = append(disclosedPaths, path)
			val := arr[2]
			if nested, ok := val.(map[string]any); ok {
				val = resolve(nested, path)
			}
			out[name] = val
		}
		return out
	}
	claims := resolve(payload, "")
	if len(used) != len(byDigest) {
		return nil, errors.New("disclosure not referenced by any _sd digest")
	}

	requested := []string{"uin", "address.locality"}
	for _, p := range disclosedPaths {
		ok := slices.ContainsFunc(requested, func(r string) bool { return r == p || strings.HasPrefix(r, p+".") || strings.HasPrefix(p, r+".") })
		if !ok {
			return nil, fmt.Errorf("unrequested claim disclosed: %s", p)
		}
	}
	for _, r := range requested {
		if _, ok := lookup(claims, r); !ok {
			return nil, fmt.Errorf("missing claim %s", r)
		}
	}
	if claims["vct"] != "https://example.com/credentials/Identity" {
		return nil, fmt.Errorf("unexpected vct %v", claims["vct"])
	}

	if kbJWT == "" {
		return nil, errors.New("missing key binding")
	}
	kbHdr, kb, err := decodeJWT(kbJWT)
	if err != nil {
		return nil, err
	}
	if kbHdr["typ"] != "kb+jwt" {
		return nil, fmt.Errorf("key binding typ %v", kbHdr["typ"])
	}
	cnf, _ := claims["cnf"].(map[string]any)
	jwk, _ := cnf["jwk"].(map[string]any)
	holder, err := ecdsaKeyFromJWK(jwk)
	if err != nil {
		return nil, fmt.Errorf("cnf.jwk: %w", err)
	}
	if err := verifyJWS(kbJWT, holder); err != nil {
		return nil, fmt.Errorf("key-binding signature: %w", err)
	}
	if kb["aud"] != v.clientID {
		return nil, fmt.Errorf("key binding aud %v", kb["aud"])
	}
	if kb["nonce"] != v.nonce {
		return nil, fmt.Errorf("key binding nonce %v", kb["nonce"])
	}
	iat, _ := kb["iat"].(float64)
	if age := time.Since(time.Unix(int64(iat), 0)); age > 5*time.Minute || age < -time.Minute {
		return nil, fmt.Errorf("key binding iat out of range (%s)", age)
	}
	sum := sha256.Sum256([]byte(strings.TrimSuffix(pres, kbJWT)))
	if kb["sd_hash"] != b64(sum[:]) {
		return nil, errors.New("key binding sd_hash mismatch")
	}
	return claims, nil
}

func ecdsaKeyFromJWK(jwk map[string]any) (*ecdsa.PublicKey, error) {
	k, err := ecdhKeyFromJWK(jwk)
	if err != nil {
		return nil, err
	}
	raw := k.Bytes()
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(raw[1:33]), Y: new(big.Int).SetBytes(raw[33:])}, nil
}
