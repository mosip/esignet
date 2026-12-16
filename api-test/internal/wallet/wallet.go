// Package wallet is an OpenID4VP holder wallet for black-box tests of eSignet's linked-wallet login
// (acr mosip:idp:acr:linked-wallet).
//
// It does what a real wallet does after the user scans the QR code: fetch the signed request
// object, issue itself an SD-JWT VC (format dc+sd-jwt) carrying the requested claims from a test
// identity, present it with a holder key-binding JWT over the request's nonce, encrypt the
// response to the verifier (direct_post.jwt: ECDH-ES + AES-GCM) and post it. It also plays the
// eSignet "/user-code" page that exchanges the response_code from the wallet redirect.
//
// The credential is issued by Issuer, normally self-signed: eSignet accepts it while its verifier
// configuration does not enforce trusted issuers, or once the issuer certificate is a trust anchor.
//
// Faults turns individual checks into deliberate violations for negative tests.
//
// Only the standard library is used, like the rest of this module.
package wallet

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mosip/esignet/api-test/internal/httpx"
	"github.com/mosip/esignet/api-test/internal/result"
)

// Actions the login browser submits on /flow/execute at the wallet step. They are the action refs of
// the prompt_wallet node in esignet-service/data/flows/flow-esignet.yaml and must match it exactly;
// TestWalletActionsMatchFlowDefinition (internal/e2e) fails when they do not.
const (
	// ActionPoll asks whether the wallet has answered yet.
	ActionPoll = "wallet_login"
	// ActionSubmitUserCode submits the code shown on the wallet device.
	ActionSubmitUserCode = "submit_user_code"
)

// Wallet is a simulated holder wallet. The zero value is not usable; use New.
type Wallet struct {
	// Client sends every request. Set its TLS and timeout policy as for any other harness call.
	Client *http.Client
	// Issuer issues the credentials this wallet presents.
	Issuer *Issuer
	// Holder is the key the credentials are bound to (cnf.jwk) and that signs key-binding JWTs.
	Holder *ecdsa.PrivateKey
	// Now is the wallet's clock; nil means time.Now.
	Now func() time.Time
	// Record, when set, receives every HTTP exchange the wallet makes, for the run report.
	Record func(result.HTTPCall)

	seq int
}

// New returns a wallet with a fresh P-256 holder key.
func New(client *http.Client, issuer *Issuer) (*Wallet, error) {
	if client == nil || issuer == nil {
		return nil, errors.New("wallet needs an HTTP client and an issuer")
	}
	holder, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Wallet{Client: client, Issuer: issuer, Holder: holder}, nil
}

func (w *Wallet) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// DeepLink is the parsed authorization request the wallet receives by QR code or deep link.
type DeepLink struct {
	ClientID   string
	RequestURI string
	// RequestURIMethod is "get" or "post": how to fetch the request object. Absent means get.
	RequestURIMethod string
}

// ParseDeepLink parses an openid4vp:// (or other scheme) authorization request link, such as the
// openid4vpWalletUri eSignet returns from /flow/execute.
func ParseDeepLink(link string) (DeepLink, error) {
	u, err := url.Parse(link)
	if err != nil {
		return DeepLink{}, fmt.Errorf("deep link: %w", err)
	}
	q := u.Query()
	dl := DeepLink{
		ClientID:         q.Get("client_id"),
		RequestURI:       q.Get("request_uri"),
		RequestURIMethod: strings.ToLower(q.Get("request_uri_method")),
	}
	if dl.RequestURI == "" {
		return DeepLink{}, fmt.Errorf("deep link has no request_uri: %s", link)
	}
	if dl.RequestURIMethod == "" {
		dl.RequestURIMethod = "get"
	}
	if dl.RequestURIMethod != "get" && dl.RequestURIMethod != "post" {
		return DeepLink{}, fmt.Errorf("deep link request_uri_method %q, want get or post", dl.RequestURIMethod)
	}
	return dl, nil
}

// DCQLQuery is the request's dcql_query (OpenID4VP §6), as much of it as the wallet uses.
type DCQLQuery struct {
	Credentials []CredentialQuery `json:"credentials"`
}

// CredentialQuery asks for one credential.
type CredentialQuery struct {
	ID     string `json:"id"`
	Format string `json:"format"`
	Meta   *struct {
		VCTValues []string `json:"vct_values"`
	} `json:"meta"`
	Claims             []ClaimsQuery `json:"claims"`
	TrustedAuthorities []struct {
		Type   string   `json:"type"`
		Values []string `json:"values"`
	} `json:"trusted_authorities"`
	RequireCryptographicHolderBinding bool `json:"require_cryptographic_holder_binding"`
}

// TrustedKeyIDs returns the issuer CA key identifiers (trusted_authorities of type aki) the request
// accepts credentials from; empty means it names none.
func (r *Request) TrustedKeyIDs() []string {
	var out []string
	for _, c := range r.DCQL.Credentials {
		for _, ta := range c.TrustedAuthorities {
			if ta.Type == "aki" {
				out = append(out, ta.Values...)
			}
		}
	}
	return out
}

// ClaimsQuery asks for one claim by path.
type ClaimsQuery struct {
	ID   string `json:"id"`
	Path []any  `json:"path"`
}

// Request is a fetched and checked request object.
type Request struct {
	// JWT is the request object as received.
	JWT    string
	Header map[string]any
	Claims map[string]any

	ClientID     string
	ResponseType string
	ResponseMode string
	ResponseURI  string
	Nonce        string
	State        string
	DCQL         DCQLQuery

	// SignatureVerified is true when the request object carried an x5c chain and its signature
	// verified against the leaf certificate. The chain itself is not checked against trust anchors.
	SignatureVerified bool
	// WalletNonce is the wallet_nonce sent with a POST fetch, echoed in the request object.
	WalletNonce string

	encKey    *ecdh.PublicKey
	encKid    string
	encValues []string
}

// FetchRequest fetches the request object a deep link points to, with the method the link asks
// for, and checks it: typ, signature (when it carries x5c), client_id, expiry, and for a POST fetch
// the echoed wallet_nonce.
func (w *Wallet) FetchRequest(ctx context.Context, dl DeepLink) (*Request, error) {
	var status int
	var body []byte
	var hdr http.Header
	var err error
	walletNonce := ""
	switch dl.RequestURIMethod {
	case "", "get":
		status, hdr, body, err = w.do(ctx, "wallet: GET request object", http.MethodGet, dl.RequestURI, "", nil)
	case "post":
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
		walletNonce = b64(nonce)
		meta, _ := json.Marshal(map[string]any{
			"vp_formats_supported": map[string]any{
				"dc+sd-jwt": map[string]any{"sd-jwt_alg_values": []string{"ES256"}, "kb-jwt_alg_values": []string{"ES256"}},
			},
		})
		form := url.Values{"wallet_nonce": {walletNonce}, "wallet_metadata": {string(meta)}}
		status, hdr, body, err = w.do(ctx, "wallet: POST request object", http.MethodPost, dl.RequestURI,
			form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	default:
		return nil, fmt.Errorf("request_uri_method %q", dl.RequestURIMethod)
	}
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, newServerError("request object", status, body)
	}
	if ct := hdr.Get("Content-Type"); !strings.HasPrefix(ct, "application/oauth-authz-req+jwt") {
		return nil, fmt.Errorf("request object Content-Type %q, want application/oauth-authz-req+jwt", ct)
	}
	req, err := parseRequestObject(strings.TrimSpace(string(body)), w.now())
	if err != nil {
		return nil, err
	}
	if dl.ClientID != "" && req.ClientID != dl.ClientID {
		return nil, fmt.Errorf("request object client_id %q does not match the deep link's %q", req.ClientID, dl.ClientID)
	}
	if walletNonce != "" {
		if got, _ := req.Claims["wallet_nonce"].(string); got != walletNonce {
			return nil, fmt.Errorf("request object wallet_nonce %q, want the %q the wallet sent", got, walletNonce)
		}
		req.WalletNonce = walletNonce
	}
	return req, nil
}

// parseRequestObject decodes and checks a signed request object.
func parseRequestObject(jar string, now time.Time) (*Request, error) {
	header, claims, err := decodeJWT(jar)
	if err != nil {
		return nil, fmt.Errorf("request object: %w", err)
	}
	if typ, _ := header["typ"].(string); typ != "oauth-authz-req+jwt" {
		return nil, fmt.Errorf("request object typ %q, want oauth-authz-req+jwt", typ)
	}
	req := &Request{JWT: jar, Header: header, Claims: claims}
	str := func(k string) string { s, _ := claims[k].(string); return s }
	req.ClientID, req.ResponseType, req.ResponseMode = str("client_id"), str("response_type"), str("response_mode")
	req.ResponseURI, req.Nonce, req.State = str("response_uri"), str("nonce"), str("state")

	if x5c, ok := header["x5c"].([]any); ok && len(x5c) > 0 {
		leafB64, _ := x5c[0].(string)
		der, err := base64.StdEncoding.DecodeString(leafB64)
		if err != nil {
			return nil, fmt.Errorf("request object x5c: %w", err)
		}
		leaf, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("request object x5c: %w", err)
		}
		if err := verifyJWS(jar, leaf.PublicKey); err != nil {
			return nil, fmt.Errorf("request object signature: %w", err)
		}
		req.SignatureVerified = true
	}

	if exp, ok := claims["exp"].(float64); ok && now.After(time.Unix(int64(exp), 0)) {
		return nil, fmt.Errorf("request object expired at %s", time.Unix(int64(exp), 0).UTC().Format(time.RFC3339))
	}
	if req.ResponseType != "vp_token" {
		return nil, fmt.Errorf("response_type %q, want vp_token", req.ResponseType)
	}
	if req.ResponseURI == "" || req.Nonce == "" || req.State == "" {
		return nil, errors.New("request object is missing response_uri, nonce or state")
	}
	if raw, ok := claims["dcql_query"]; ok {
		j, _ := json.Marshal(raw)
		if err := json.Unmarshal(j, &req.DCQL); err != nil {
			return nil, fmt.Errorf("dcql_query: %w", err)
		}
	}
	if len(req.DCQL.Credentials) == 0 {
		return nil, errors.New("request object has no dcql_query credentials")
	}

	switch req.ResponseMode {
	case "direct_post.jwt":
		md, _ := claims["client_metadata"].(map[string]any)
		jwks, _ := md["jwks"].(map[string]any)
		keys, _ := jwks["keys"].([]any)
		for _, k := range keys {
			jwk, _ := k.(map[string]any)
			if use, _ := jwk["use"].(string); use != "" && use != "enc" {
				continue
			}
			key, err := ecdhKeyFromJWK(jwk)
			if err != nil {
				continue
			}
			req.encKey = key
			req.encKid, _ = jwk["kid"].(string)
			break
		}
		if req.encKey == nil {
			return nil, errors.New("direct_post.jwt request has no usable EC encryption key in client_metadata.jwks")
		}
		if vals, ok := md["encrypted_response_enc_values_supported"].([]any); ok {
			for _, v := range vals {
				if s, ok := v.(string); ok {
					req.encValues = append(req.encValues, s)
				}
			}
		}
	case "direct_post":
	default:
		return nil, fmt.Errorf("unsupported response_mode %q", req.ResponseMode)
	}
	return req, nil
}

// responseEnc picks the content encryption for the response: A128GCM (OpenID4VP's default)
// unless the verifier lists only other AES-GCM values.
func (r *Request) responseEnc() (string, error) {
	if len(r.encValues) == 0 || slices.Contains(r.encValues, "A128GCM") {
		return "A128GCM", nil
	}
	for _, v := range r.encValues {
		if _, err := gcmKeyLen(v); err == nil {
			return v, nil
		}
	}
	return "", fmt.Errorf("no supported encryption among %v", r.encValues)
}

// Faults are deliberate protocol violations for negative tests. The zero value is a correct wallet.
type Faults struct {
	// WrongNonce signs the key binding over a different nonce than the request's.
	WrongNonce bool
	// WrongAudience addresses the key binding to someone other than the request's client_id.
	WrongAudience bool
	// NoKeyBinding leaves the key-binding JWT off the presentation.
	NoKeyBinding bool
	// StaleKeyBinding backdates the key-binding JWT's iat by this much.
	StaleKeyBinding time.Duration
	// BadIssuerSignature corrupts the issuer JWT's signature.
	BadIssuerSignature bool
	// BadKeyBindingSignature signs the key binding with a key other than the one in cnf.
	BadKeyBindingSignature bool
	// WrongVCT issues the credential with this vct instead of the requested one.
	WrongVCT string
	// ExtraDisclosures also reveals these claims (dotted paths), unrequested.
	ExtraDisclosures []string
	// OmitClaims leaves these requested claims (dotted paths) out of the credential.
	OmitClaims []string
	// WrongCredentialID keys the vp_token by an id the DCQL query does not use.
	WrongCredentialID bool
	// WrongState puts a different state inside the encrypted response.
	WrongState bool
	// Unencrypted posts vp_token in the clear even though the request asks for direct_post.jwt.
	Unencrypted bool
}

// Presentation is what the wallet built and sent for a request.
type Presentation struct {
	// VPToken is the vp_token: DCQL credential id -> presentations.
	VPToken map[string][]string
	// Disclosed lists the claim paths the presentation reveals.
	Disclosed []string
	// RedirectURI is the verifier's redirect_uri from the response, if any. When user-code
	// confirmation is on, its fragment carries the response_code.
	RedirectURI string
	// ResponseCode is the response_code from RedirectURI's fragment, if any.
	ResponseCode string
}

// Present builds a presentation for the request's first credential query from identity (the test
// holder's claims, nested objects for nested paths), sends it, and returns what was sent. identity
// must hold every requested claim unless Faults.OmitClaims drops it. A rejection by the verifier is
// returned as *ServerError alongside the presentation that was sent.
func (w *Wallet) Present(ctx context.Context, req *Request, identity map[string]any, f Faults) (*Presentation, error) {
	cq := req.DCQL.Credentials[0]
	if cq.Format != "" && cq.Format != "dc+sd-jwt" {
		return nil, fmt.Errorf("credential query %q asks for format %q; the wallet issues dc+sd-jwt only", cq.ID, cq.Format)
	}

	requested, err := requestedPaths(cq)
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	for _, p := range append(slices.Clone(requested), f.ExtraDisclosures...) {
		if slices.Contains(f.OmitClaims, p) {
			continue
		}
		v, ok := lookup(identity, p)
		if !ok {
			return nil, fmt.Errorf("identity has no claim %q (requested by credential query %q)", p, cq.ID)
		}
		setPath(claims, p, v)
	}

	vct := f.WrongVCT
	if vct == "" && cq.Meta != nil && len(cq.Meta.VCTValues) > 0 {
		vct = cq.Meta.VCTValues[0]
	}
	if vct == "" {
		vct = "urn:eu.europa.ec.eudi:pid:1"
	}

	now := w.now()
	cred, err := w.Issuer.issue(vct, claims, &w.Holder.PublicKey, now)
	if err != nil {
		return nil, fmt.Errorf("issue credential: %w", err)
	}
	if f.BadIssuerSignature {
		cred.issuerJWT = corruptSignature(cred.issuerJWT)
	}

	var ds []disclosure
	var disclosed []string
	seen := map[string]bool{}
	for _, p := range append(slices.Clone(requested), f.ExtraDisclosures...) {
		if slices.Contains(f.OmitClaims, p) {
			continue
		}
		chain, err := cred.disclosuresFor(p)
		if err != nil {
			return nil, err
		}
		for _, d := range chain {
			if !seen[d.path] {
				seen[d.path] = true
				ds = append(ds, d)
				disclosed = append(disclosed, d.path)
			}
		}
	}

	var kb *keyBinding
	if !f.NoKeyBinding {
		kb = &keyBinding{audience: req.ClientID, nonce: req.Nonce, iat: now.Add(-f.StaleKeyBinding)}
		if f.WrongNonce {
			kb.nonce = req.Nonce + "-wrong"
		}
		if f.WrongAudience {
			kb.audience = "not-" + req.ClientID
		}
	}
	signer := w.Holder
	if f.BadKeyBindingSignature {
		if signer, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return nil, err
		}
	}
	vp, err := cred.present(ds, signer, kb)
	if err != nil {
		return nil, err
	}

	id := cq.ID
	if f.WrongCredentialID {
		id = cq.ID + "-unknown"
	}
	pres := &Presentation{VPToken: map[string][]string{id: {vp}}, Disclosed: disclosed}

	form, err := w.responseForm(req, pres.VPToken, f)
	if err != nil {
		return pres, err
	}
	status, _, body, err := w.do(ctx, "wallet: POST authorization response", http.MethodPost, req.ResponseURI,
		form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return pres, err
	}
	if status != http.StatusOK {
		return pres, newServerError("authorization response", status, body)
	}
	var ack struct {
		RedirectURI string `json:"redirect_uri"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &ack); err != nil {
			return pres, fmt.Errorf("authorization response ack: %w", err)
		}
	}
	pres.RedirectURI = ack.RedirectURI
	pres.ResponseCode = ResponseCodeFromRedirect(ack.RedirectURI)
	return pres, nil
}

// responseForm builds the form the wallet posts to response_uri.
func (w *Wallet) responseForm(req *Request, vpToken map[string][]string, f Faults) (url.Values, error) {
	state := req.State
	if f.WrongState {
		state = req.State + "-wrong"
	}
	if req.ResponseMode == "direct_post" || f.Unencrypted {
		tok, err := json.Marshal(vpToken)
		if err != nil {
			return nil, err
		}
		return url.Values{"state": {state}, "vp_token": {string(tok)}}, nil
	}
	enc, err := req.responseEnc()
	if err != nil {
		return nil, err
	}
	plaintext, err := json.Marshal(map[string]any{"vp_token": vpToken, "state": state})
	if err != nil {
		return nil, err
	}
	jwe, err := encryptECDHES(req.encKey, req.encKid, enc, plaintext)
	if err != nil {
		return nil, fmt.Errorf("encrypt response: %w", err)
	}
	return url.Values{"state": {req.State}, "response": {jwe}}, nil
}

// Decline answers the request with an OAuth error instead of a presentation, as a wallet does when
// the user refuses (errCode is typically access_denied).
func (w *Wallet) Decline(ctx context.Context, req *Request, errCode, description string) error {
	form := url.Values{"state": {req.State}, "error": {errCode}}
	if description != "" {
		form.Set("error_description", description)
	}
	status, _, body, err := w.do(ctx, "wallet: POST error response", http.MethodPost, req.ResponseURI,
		form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return newServerError("error response", status, body)
	}
	return nil
}

// ResponseCodeFromRedirect returns the response_code from a wallet redirect URI's fragment, or "".
func ResponseCodeFromRedirect(redirect string) string {
	_, frag, ok := strings.Cut(redirect, "#")
	if !ok {
		return ""
	}
	v, err := url.ParseQuery(frag)
	if err != nil {
		return ""
	}
	return v.Get("response_code")
}

// CodeExchange is the result of exchanging a response_code.
type CodeExchange struct {
	// Completed is true when the binding matched: the login completes on the next flow poll.
	Completed bool `json:"completed"`
	// UserCode is issued instead when the binding did not match (the wallet ran on another
	// device); the user types it into the login browser.
	UserCode string `json:"user_code"`
	// ExpiresIn is the user code's lifetime in seconds.
	ExpiresIn int `json:"expires_in"`
}

// ExchangeResponseCode does what eSignet's "/user-code" page does after the wallet redirect: post
// the state, the response_code and the login browser's binding (openid4vpBinding from
// /flow/execute; empty when this browser did not start the login) to /openid4vp/response-code.
// The endpoint is found next to the request's response_uri.
func (w *Wallet) ExchangeResponseCode(ctx context.Context, req *Request, responseCode, binding string) (*CodeExchange, error) {
	endpoint, err := responseCodeEndpoint(req.ResponseURI)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{"state": req.State, "response_code": responseCode, "binding": binding})
	status, _, rb, err := w.do(ctx, "user-code page: POST response code", http.MethodPost, endpoint,
		string(body), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, newServerError("response code exchange", status, rb)
	}
	var out CodeExchange
	if err := json.Unmarshal(rb, &out); err != nil {
		return nil, fmt.Errorf("response code exchange: %w", err)
	}
	return &out, nil
}

// responseCodeEndpoint derives /openid4vp/response-code from the response_uri
// (.../openid4vp/response?state=...).
func responseCodeEndpoint(responseURI string) (string, error) {
	u, err := url.Parse(responseURI)
	if err != nil {
		return "", fmt.Errorf("response_uri: %w", err)
	}
	if !strings.HasSuffix(u.Path, "/response") {
		return "", fmt.Errorf("response_uri %q does not end in /response", responseURI)
	}
	u.Path += "-code"
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// ServerError is a non-200 answer from a verifier endpoint, with eSignet's error code when the body
// has one (e.g. EUDI-1002).
type ServerError struct {
	Op     string
	Status int
	Code   string
	Body   string
}

func (e *ServerError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s: HTTP %d %s", e.Op, e.Status, e.Code)
	}
	return fmt.Sprintf("%s: HTTP %d: %s", e.Op, e.Status, e.Body)
}

func newServerError(op string, status int, body []byte) *ServerError {
	var b struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &b)
	return &ServerError{Op: op, Status: status, Code: b.Code, Body: string(body)}
}

// do sends one request and records it.
func (w *Wallet) do(ctx context.Context, label, method, u, body string, headers map[string]string) (int, http.Header, []byte, error) {
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return 0, nil, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w.seq++
	rec := result.HTTPCall{Seq: w.seq, At: time.Now().UnixNano(), Label: label, Method: method, URL: u,
		ReqBody: body, ReqHeaders: httpx.CloneHeader(req.Header)}
	resp, err := w.Client.Do(req)
	if err != nil {
		w.record(rec)
		return 0, nil, nil, fmt.Errorf("%s: %w", label, err)
	}
	defer func() { _ = resp.Body.Close() }()
	rb, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	rec.Status, rec.RespHeaders, rec.RespBody = resp.StatusCode, httpx.CloneHeader(resp.Header), string(rb)
	w.record(rec)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s: read body: %w", label, err)
	}
	return resp.StatusCode, resp.Header, rb, nil
}

func (w *Wallet) record(c result.HTTPCall) {
	if w.Record != nil {
		w.Record(c)
	}
}

// requestedPaths returns the dotted claim paths a credential query asks for. A path stops at its
// first non-string segment (an array index or null), so the whole array claim is requested.
func requestedPaths(cq CredentialQuery) ([]string, error) {
	var out []string
	for _, c := range cq.Claims {
		var segs []string
		for _, s := range c.Path {
			name, ok := s.(string)
			if !ok {
				break
			}
			segs = append(segs, name)
		}
		if len(segs) == 0 {
			return nil, fmt.Errorf("credential query %q has a claim path with no object member: %v", cq.ID, c.Path)
		}
		if p := strings.Join(segs, "."); !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// RequestedClaims returns the dotted claim paths the request's first credential query asks for:
// the claims Present will disclose.
func (r *Request) RequestedClaims() ([]string, error) {
	if len(r.DCQL.Credentials) == 0 {
		return nil, errors.New("request object has no dcql_query credentials")
	}
	return requestedPaths(r.DCQL.Credentials[0])
}

// HasClaim reports whether identity holds a value at the dotted path.
func HasClaim(identity map[string]any, path string) bool {
	_, ok := lookup(identity, path)
	return ok
}

// SetClaim sets the dotted path in identity, creating nested objects on the way.
func SetClaim(identity map[string]any, path string, v any) { setPath(identity, path, v) }

// lookup returns the value at a dotted path in nested maps. A flat key containing dots (as in a
// map keyed "address.locality") is tried first.
func lookup(m map[string]any, path string) (any, bool) {
	if v, ok := m[path]; ok {
		return v, true
	}
	var cur any = m
	for _, seg := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[seg]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// setPath sets a dotted path in nested maps, creating objects on the way.
func setPath(m map[string]any, path string, v any) {
	segs := strings.Split(path, ".")
	for _, seg := range segs[:len(segs)-1] {
		next, ok := m[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[seg] = next
		}
		m = next
	}
	m[segs[len(segs)-1]] = v
}

// corruptSignature flips a bit in a compact JWS's signature.
func corruptSignature(jws string) string {
	i := strings.LastIndex(jws, ".")
	sig, err := b64Decode(jws[i+1:])
	if err != nil || len(sig) == 0 {
		return jws + "x"
	}
	sig[0] ^= 0x01
	return jws[:i+1] + b64(sig)
}
