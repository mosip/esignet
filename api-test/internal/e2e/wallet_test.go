package e2e

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mosip/esignet/api-test/internal/esignet"
	"github.com/mosip/esignet/api-test/internal/result"
	"github.com/mosip/esignet/api-test/internal/wallet"
)

func TestWalletSpecValidate(t *testing.T) {
	cases := []struct {
		name string
		spec *WalletSpec
		want string // substring of the error; "" means valid
	}{
		{"nil", nil, ""},
		{"zero", &WalletSpec{}, ""},
		{"other device with wrong code", &WalletSpec{Device: "other", UserCode: "000000"}, ""},
		{"unknown device", &WalletSpec{Device: "phone"}, "wallet.device"},
		{"user code on same device", &WalletSpec{UserCode: "000000"}, "user_code needs"},
		{"decline with faults", &WalletSpec{Decline: true, Faults: WalletFaults{WrongNonce: true}}, "decline"},
		{"decline with expected error", &WalletSpec{Decline: true, ExpectVerifierError: "EUDI-1003"}, "decline"},
	}
	for _, tc := range cases {
		got := tc.spec.validate()
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: validate() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestScenarioConfigErrorWallet(t *testing.T) {
	if msg := scenarioConfigError(Scenario{AuthFactor: "otp", Wallet: &WalletSpec{}}); !strings.Contains(msg, "auth_factor \"wallet\"") {
		t.Errorf("wallet block on an otp scenario: %q", msg)
	}
	if msg := scenarioConfigError(Scenario{AuthFactor: "wallet", Wallet: &WalletSpec{Device: "x"}}); !strings.Contains(msg, "wallet.device") {
		t.Errorf("bad wallet block not reported: %q", msg)
	}
	if msg := scenarioConfigError(Scenario{AuthFactor: "wallet"}); msg != "" {
		t.Errorf("plain wallet scenario rejected: %q", msg)
	}
}

func TestWalletFaultsMapping(t *testing.T) {
	f := WalletFaults{WrongNonce: true, StaleKeyBindingSeconds: 90, ExtraDisclosures: []string{"x"}, Unencrypted: true}.toWallet()
	if !f.WrongNonce || f.StaleKeyBinding != 90*time.Second || len(f.ExtraDisclosures) != 1 || !f.Unencrypted {
		t.Errorf("toWallet() = %+v", f)
	}
	if !(WalletFaults{}).isZero() || (WalletFaults{WrongState: true}).isZero() {
		t.Error("isZero wrong")
	}
}

func TestPickAction(t *testing.T) {
	actions := []string{"action_wallet_confirm", "action_wallet_poll", "BACK_BUTTON"}
	if a, err := pickAction(actions, "poll"); err != nil || a != "action_wallet_poll" {
		t.Errorf("poll: %q %v", a, err)
	}
	if _, err := pickAction([]string{"BACK_BUTTON"}, "poll"); err == nil {
		t.Error("missing poll action accepted")
	}
}

func newTestHandler(t *testing.T, spec *WalletSpec) *walletHandler {
	t.Helper()
	h, err := newWalletHandler(http.DefaultClient, spec, map[string]string{esignet.Normalize("individualId"): "2923973658"})
	if err != nil {
		t.Fatal(err)
	}
	h.sleep = func(context.Context, time.Duration) error { return nil }
	return h
}

func walletRequest(paths ...[]any) *wallet.Request {
	cq := wallet.CredentialQuery{ID: "pid"}
	for _, p := range paths {
		cq.Claims = append(cq.Claims, wallet.ClaimsQuery{Path: p})
	}
	return &wallet.Request{DCQL: wallet.DCQLQuery{Credentials: []wallet.CredentialQuery{cq}}}
}

func TestWalletHandlerBindSubject(t *testing.T) {
	// The subject claim is whatever the request asks for, not a fixed name.
	h := newTestHandler(t, &WalletSpec{Claims: map[string]any{"given_name": "W"}})
	if err := h.bindSubject(walletRequest([]any{"personal_administrative_number"})); err != nil {
		t.Fatal(err)
	}
	if h.holder["personal_administrative_number"] != "2923973658" || h.holder["given_name"] != "W" {
		t.Errorf("holder = %v", h.holder)
	}

	// Several requested claims: ambiguous without subject_claim.
	h = newTestHandler(t, nil)
	if err := h.bindSubject(walletRequest([]any{"uin"}, []any{"given_name"})); err == nil || !strings.Contains(err.Error(), "subject_claim") {
		t.Errorf("ambiguous request: %v", err)
	}
	h = newTestHandler(t, &WalletSpec{SubjectClaim: "id.uin"})
	if err := h.bindSubject(walletRequest([]any{"id", "uin"}, []any{"given_name"})); err != nil {
		t.Fatal(err)
	}
	if id, _ := h.holder["id"].(map[string]any); id["uin"] != "2923973658" {
		t.Errorf("nested subject claim: %v", h.holder)
	}

	// wallet.subject replaces the configured id; a scenario claim for the subject wins over both.
	h = newTestHandler(t, &WalletSpec{Subject: "0000000000"})
	_ = h.bindSubject(walletRequest([]any{"personal_administrative_number"}))
	if h.holder["personal_administrative_number"] != "0000000000" {
		t.Errorf("subject override: %v", h.holder)
	}
	h = newTestHandler(t, &WalletSpec{Subject: "0000000000", Claims: map[string]any{"personal_administrative_number": "1111111111"}})
	_ = h.bindSubject(walletRequest([]any{"personal_administrative_number"}))
	if h.holder["personal_administrative_number"] != "1111111111" {
		t.Errorf("scenario claim must win: %v", h.holder)
	}
}

func TestWalletHandlerUserCode(t *testing.T) {
	actions := []string{"action_wallet_confirm", "action_wallet_poll"}
	noRecord := func(result.HTTPCall) {}

	h := newTestHandler(t, nil)
	if _, _, err := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord); err == nil {
		t.Error("user code requested before any was issued: want an error")
	}

	h.userCode = "482913"
	a, in, err := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord)
	if err != nil || a != "action_wallet_confirm" || in["user_code"] != "482913" {
		t.Errorf("confirm = %q %v %v", a, in, err)
	}

	h = newTestHandler(t, &WalletSpec{Device: "other", UserCode: "000000"})
	h.userCode = "482913"
	if _, in, _ := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord); in["user_code"] != "000000" {
		t.Errorf("wrong-code scenario typed %v", in)
	}
}

func TestWalletHandlerPollBudget(t *testing.T) {
	h := newTestHandler(t, nil)
	h.answered = "openid4vp://?request_uri=x" // the wallet already answered this request
	step := esignet.WalletStep{DeepLink: h.answered, Actions: []string{"action_wallet_poll"}}
	for i := 0; i < walletMaxPolls; i++ {
		if a, _, err := h.WalletStep(context.Background(), step, func(result.HTTPCall) {}); err != nil || a != "action_wallet_poll" {
			t.Fatalf("poll %d: %q %v", i, a, err)
		}
	}
	if _, _, err := h.WalletStep(context.Background(), step, func(result.HTTPCall) {}); err == nil || !strings.Contains(err.Error(), "still pending") {
		t.Errorf("poll past the budget: %v", err)
	}
}

func TestClientPoolKeysByACR(t *testing.T) {
	p := &clientPool{spec: Spec{Acr: []string{"mosip:idp:acr:generated-code"}}}
	shared := p.key(ClientConfig{}, nil)
	wallet := p.key(ClientConfig{}, []string{"mosip:idp:acr:linked-wallet"})
	walletPKCE := p.key(ClientConfig{RequirePKCE: true}, []string{"mosip:idp:acr:linked-wallet"})
	if shared == wallet || wallet == walletPKCE || shared != (ClientConfig{}).key() {
		t.Errorf("keys not distinct: %q %q %q", shared, wallet, walletPKCE)
	}
	if got := p.acrFor(nil); len(got) != 1 || got[0] != "mosip:idp:acr:generated-code" {
		t.Errorf("acrFor(nil) = %v, want the spec's", got)
	}
	if got := p.acrFor([]string{"mosip:idp:acr:linked-wallet"}); got[0] != "mosip:idp:acr:linked-wallet" {
		t.Errorf("acrFor(own) = %v", got)
	}
}
