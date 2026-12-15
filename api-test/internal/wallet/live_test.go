package wallet

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"
)

// TestLiveAgainstESignet checks the simulator against a running eSignet, end to end until the login
// completes (or reaches the consent screen, when the requested claims need consent). It is skipped unless WALLET_LIVE_ESIGNET_URL is set, e.g.
//
//	WALLET_LIVE_ESIGNET_URL=http://localhost:8080 WALLET_LIVE_INDIVIDUAL_ID=1774231323 \
//	  go test ./internal/wallet -run Live -v
//
// The target needs: client management without scope enforcement, the linked-wallet flow, a
// verifier configuration that accepts a self-issued credential (no trusted-issuer enforcement)
// asking for the "uin" claim, and an authn provider that accepts wallet credentials for
// WALLET_LIVE_INDIVIDUAL_ID (the mock provider with mock-identity-system).
func TestLiveAgainstESignet(t *testing.T) {
	base := os.Getenv("WALLET_LIVE_ESIGNET_URL")
	if base == "" {
		t.Skip("WALLET_LIVE_ESIGNET_URL not set")
	}
	individualID := os.Getenv("WALLET_LIVE_INDIVIDUAL_ID")
	if individualID == "" {
		t.Fatal("WALLET_LIVE_INDIVIDUAL_ID not set")
	}
	holder := map[string]any{"uin": individualID}
	clientID := liveRegisterClient(t, base)

	t.Run("same device completes with the binding", func(t *testing.T) {
		lf := liveStartWalletStep(t, base, clientID)
		w := newTestWallet(t)
		req := lf.fetch(t, w)
		pres, err := w.Present(context.Background(), req, holder, Faults{})
		if err != nil {
			t.Fatalf("Present: %v", err)
		}
		if pres.ResponseCode == "" {
			t.Fatalf("no response_code (user-code confirmation off?) in %q", pres.RedirectURI)
		}
		ex, err := w.ExchangeResponseCode(context.Background(), req, pres.ResponseCode, lf.binding)
		if err != nil || !ex.Completed {
			t.Fatalf("ExchangeResponseCode = %+v, %v; want completed", ex, err)
		}
		lf.expectLoggedIn(t, lf.execute(t, "action_wallet_poll", nil))
	})

	t.Run("other device confirms with a user code", func(t *testing.T) {
		lf := liveStartWalletStep(t, base, clientID)
		w := newTestWallet(t)
		req := lf.fetch(t, w)
		pres, err := w.Present(context.Background(), req, holder, Faults{})
		if err != nil {
			t.Fatalf("Present: %v", err)
		}
		ex, err := w.ExchangeResponseCode(context.Background(), req, pres.ResponseCode, "")
		if err != nil || ex.UserCode == "" {
			t.Fatalf("ExchangeResponseCode = %+v, %v; want a user code", ex, err)
		}
		step := lf.execute(t, "action_wallet_poll", nil)
		if step.Data.AdditionalData["openid4vpUserCodeRequired"] != "true" {
			t.Fatalf("poll did not ask for the user code: %+v", step)
		}
		lf.expectLoggedIn(t, lf.execute(t, "action_wallet_confirm", map[string]string{"user_code": ex.UserCode}))
	})

	t.Run("wrong nonce is rejected and fails the login", func(t *testing.T) {
		lf := liveStartWalletStep(t, base, clientID)
		w := newTestWallet(t)
		req := lf.fetch(t, w)
		_, err := w.Present(context.Background(), req, holder, Faults{WrongNonce: true})
		var se *ServerError
		if !errors.As(err, &se) || se.Status != http.StatusBadRequest || se.Code != "EUDI-1003" {
			t.Fatalf("Present = %v, want 400 EUDI-1003", err)
		}
		step := lf.execute(t, "action_wallet_poll", nil)
		if step.FlowStatus != "ERROR" || step.Error.Code != "FET-1079" {
			t.Fatalf("poll after rejection = %s %s, want ERROR FET-1079", step.FlowStatus, step.Error.Code)
		}
	})
}

type liveFlow struct {
	base, executionID, challenge, binding string
	deepLink                              DeepLink
}

type liveStep struct {
	FlowStatus     string `json:"flowStatus"`
	ChallengeToken string `json:"challengeToken"`
	Assertion      string `json:"assertion"`
	Data           struct {
		Actions []struct {
			Ref string `json:"ref"`
		} `json:"actions"`
		AdditionalData map[string]string `json:"additionalData"`
	} `json:"data"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func livePost(t *testing.T, u string, body any, out any) int {
	t.Helper()
	j, _ := json.Marshal(body)
	resp, err := http.Post(u, "application/json", bytes.NewReader(j))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
	return resp.StatusCode
}

func liveRegisterClient(t *testing.T, base string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	clientID := "wallet-live-" + randStr()[:8]
	jwk := map[string]any{"kty": "RSA", "kid": clientID, "use": "sig", "n": b64(key.N.Bytes()),
		"e": b64(big.NewInt(int64(key.E)).Bytes())}
	var resp struct {
		Errors []any `json:"errors"`
	}
	status := livePost(t, base+"/client-mgmt/client", map[string]any{
		"requestTime": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"request": map[string]any{
			"clientId": clientID, "clientName": "wallet live", "clientNameLangMap": map[string]string{"eng": "wallet live"},
			"relyingPartyId": "wallet-live", "logoUri": "https://example.com/logo.png",
			"redirectUris": []string{"https://client.example.com/cb"}, "userClaims": []string{"name"},
			"authContextRefs": []string{"mosip:idp:acr:linked-wallet"}, "publicKey": jwk,
			"grantTypes": []string{"authorization_code"}, "clientAuthMethods": []string{"private_key_jwt"},
		},
	}, &resp)
	if status != http.StatusOK || len(resp.Errors) > 0 {
		t.Fatalf("register client: HTTP %d %v", status, resp.Errors)
	}
	return clientID
}

// liveStartWalletStep runs authorize and the first /flow/execute, which (linked-wallet being the
// only ACR) lands on the wallet step.
func liveStartWalletStep(t *testing.T, base, clientID string) *liveFlow {
	t.Helper()
	q := url.Values{"client_id": {clientID}, "redirect_uri": {"https://client.example.com/cb"}, "response_type": {"code"},
		"scope": {"openid"}, "state": {"s"}, "nonce": {"n"}, "acr_values": {"mosip:idp:acr:linked-wallet"}}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(base + "/oauth2/authorize?" + q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || loc.Query().Get("executionId") == "" {
		t.Fatalf("authorize: HTTP %d Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	lf := &liveFlow{base: base, executionID: loc.Query().Get("executionId")}
	var step liveStep
	livePost(t, base+"/flow/execute", map[string]any{"executionId": lf.executionID}, &step)
	ad := step.Data.AdditionalData
	if ad["openid4vpWalletUri"] == "" {
		t.Fatalf("first flow step is not the wallet step: %+v", step)
	}
	if lf.deepLink, err = ParseDeepLink(ad["openid4vpWalletUri"]); err != nil {
		t.Fatal(err)
	}
	lf.challenge, lf.binding = step.ChallengeToken, ad["openid4vpBinding"]
	return lf
}

func (lf *liveFlow) fetch(t *testing.T, w *Wallet) *Request {
	t.Helper()
	req, err := w.FetchRequest(context.Background(), lf.deepLink)
	if err != nil {
		t.Fatalf("FetchRequest: %v", err)
	}
	return req
}

func (lf *liveFlow) execute(t *testing.T, action string, inputs map[string]string) liveStep {
	t.Helper()
	body := map[string]any{"executionId": lf.executionID, "challengeToken": lf.challenge, "action": action}
	if inputs != nil {
		body["inputs"] = inputs
	}
	var step liveStep
	livePost(t, lf.base+"/flow/execute", body, &step)
	if step.ChallengeToken != "" {
		lf.challenge = step.ChallengeToken
	}
	return step
}

// expectLoggedIn checks the flow got past the wallet step: the presentation verified and the authn
// provider accepted the holder. The flow then completes with an assertion, or (when the requested
// claims need consent) shows the consent screen.
func (lf *liveFlow) expectLoggedIn(t *testing.T, step liveStep) {
	t.Helper()
	var refs []string
	for _, a := range step.Data.Actions {
		refs = append(refs, a.Ref)
	}
	switch {
	case step.FlowStatus == "COMPLETE" && step.Assertion != "":
	case step.FlowStatus == "INCOMPLETE" && slices.Contains(refs, "action_allow"):
	default:
		t.Fatalf("after the wallet step: %s %s actions %v, want COMPLETE or the consent screen (%s)",
			step.FlowStatus, step.Error.Code, refs, fmt.Sprint(step.Data.AdditionalData))
	}
}
