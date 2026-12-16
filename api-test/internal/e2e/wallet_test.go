package e2e

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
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
		{"post request object", &WalletSpec{RequestURIMethod: "post"}, ""},
		{"unknown request method", &WalletSpec{RequestURIMethod: "put"}, "wallet.request_uri_method"},
		{"chained issuer", &WalletSpec{Issuer: "trusted_chain"}, ""},
		{"unknown issuer kind", &WalletSpec{Issuer: "self"}, "wallet.issuer"},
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

func TestRequireAction(t *testing.T) {
	actions := []string{wallet.ActionSubmitUserCode, wallet.ActionPoll, "BACK_BUTTON"}
	if a, err := requireAction(actions, wallet.ActionPoll); err != nil || a != wallet.ActionPoll {
		t.Errorf("poll: %q %v", a, err)
	}
	// Only an exact ref counts, not one that merely contains the name.
	if _, err := requireAction([]string{wallet.ActionPoll + "_v2", "BACK_BUTTON"}, wallet.ActionPoll); err == nil {
		t.Error("missing poll action accepted")
	}
}

// flowDefinition is the flow eSignet ships, relative to this package.
const flowDefinition = "../../../esignet-service/data/flows/flow-esignet.yaml"

// TestWalletActionsMatchFlowDefinition checks the harness's wallet actions against the flow eSignet
// ships, so renaming one there fails here rather than in every wallet scenario. This module is
// standard library only, so the prompt_wallet node is read with regular expressions, not a YAML parser.
func TestWalletActionsMatchFlowDefinition(t *testing.T) {
	raw, err := os.ReadFile(flowDefinition)
	if err != nil {
		t.Fatalf("read the flow definition: %v", err)
	}
	flow := strings.ReplaceAll(string(raw), "\r\n", "\n")

	_, node, ok := strings.Cut(flow, "\n  - id: prompt_wallet\n")
	if !ok {
		t.Fatalf("%s has no prompt_wallet node", flowDefinition)
	}
	node, _, _ = strings.Cut(node, "\n  - id: ") // up to the next node
	view, prompts, ok := strings.Cut(node, "\n    prompts:\n")
	if !ok {
		t.Fatal("prompt_wallet has no prompts")
	}

	// What the login page submits: the WLA component polls with its own id, and its Verify button
	// submits submitAction.
	first := func(what, pattern string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(view)
		if m == nil {
			t.Fatalf("prompt_wallet: cannot find the %s", what)
		}
		return m[1]
	}
	if got := first("WLA component id", `- id: (\S+)\n\s+ref: \S+\n\s+type: WLA\b`); got != wallet.ActionPoll {
		t.Errorf("the login page polls with %q, but wallet.ActionPoll is %q", got, wallet.ActionPoll)
	}
	if got := first("submitAction", `\n\s+submitAction: (\S+)`); got != wallet.ActionSubmitUserCode {
		t.Errorf("the login page submits the user code with %q, but wallet.ActionSubmitUserCode is %q", got, wallet.ActionSubmitUserCode)
	}

	// What the flow accepts.
	var refs []string
	for _, m := range regexp.MustCompile(`action:\n\s+ref: (\S+)`).FindAllStringSubmatch(prompts, -1) {
		refs = append(refs, m[1])
	}
	for _, want := range []string{wallet.ActionPoll, wallet.ActionSubmitUserCode} {
		if !slices.Contains(refs, want) {
			t.Errorf("prompt_wallet accepts actions %v, not the harness's %q", refs, want)
		}
	}
}

func newTestHandler(t *testing.T, spec *WalletSpec) *walletHandler {
	t.Helper()
	h, err := newWalletHandler(http.DefaultClient, spec, WalletIssuers{}, map[string]string{esignet.Normalize("individualId"): "2923973658"})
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
	actions := []string{wallet.ActionSubmitUserCode, wallet.ActionPoll}
	noRecord := func(result.HTTPCall) {}

	h := newTestHandler(t, nil)
	if _, _, err := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord); err == nil {
		t.Error("user code requested before any was issued: want an error")
	}

	h.userCode = "482913"
	a, in, err := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord)
	if err != nil || a != wallet.ActionSubmitUserCode || in["user_code"] != "482913" {
		t.Errorf("confirm = %q %v %v", a, in, err)
	}

	h = newTestHandler(t, &WalletSpec{Device: "other", UserCode: "000000"})
	h.userCode = "482913"
	if _, in, _ := h.WalletStep(context.Background(), esignet.WalletStep{UserCodeRequired: true, Actions: actions}, noRecord); in["user_code"] != "000000" {
		t.Errorf("wrong-code scenario typed %v", in)
	}
}

// The scenario's request_uri_method wins over the deep link's; without one the link decides.
func TestWalletHandlerRequestURIMethod(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method
		w.WriteHeader(http.StatusNotFound) // the method is all this test needs
	}))
	defer srv.Close()
	for _, tc := range []struct{ spec, link, want string }{
		{"", "get", http.MethodGet},
		{"", "post", http.MethodPost},
		{"post", "get", http.MethodPost},
		{"get", "post", http.MethodGet},
	} {
		got = ""
		h := newTestHandler(t, &WalletSpec{RequestURIMethod: tc.spec})
		link := "openid4vp://?request_uri=" + url.QueryEscape(srv.URL) + "&request_uri_method=" + tc.link
		step := esignet.WalletStep{DeepLink: link, Actions: []string{wallet.ActionPoll}}
		if _, _, err := h.WalletStep(context.Background(), step, func(result.HTTPCall) {}); err == nil {
			t.Errorf("spec %q, link %q: want the 404 reported", tc.spec, tc.link)
		}
		if got != tc.want {
			t.Errorf("spec %q, link %q: fetched with %q, want %q", tc.spec, tc.link, got, tc.want)
		}
	}
}

func TestWalletIssuersMissing(t *testing.T) {
	iss := &wallet.Issuer{}
	for _, tc := range []struct {
		have WalletIssuers
		spec *WalletSpec
		want string
	}{
		{WalletIssuers{}, nil, ""},
		{WalletIssuers{}, &WalletSpec{}, ""},
		{WalletIssuers{}, &WalletSpec{Issuer: "unknown"}, "e2e.wallet.trusted_issuer_file"},
		{WalletIssuers{Trusted: iss}, &WalletSpec{Issuer: "unknown"}, ""},
		{WalletIssuers{Trusted: iss}, &WalletSpec{Issuer: "unlisted"}, "e2e.wallet.unlisted_issuer_file"},
		{WalletIssuers{Trusted: iss, Unlisted: iss}, &WalletSpec{Issuer: "unlisted"}, ""},
	} {
		if got := tc.have.missing(tc.spec); got != tc.want {
			t.Errorf("missing(%+v) = %q, want %q", tc.spec, got, tc.want)
		}
	}
}

func TestWalletHandlerTrustedAuthorities(t *testing.T) {
	newIssuer := func() *wallet.Issuer {
		iss, err := wallet.NewSelfSignedIssuer("https://issuer.example")
		if err != nil {
			t.Fatal(err)
		}
		return iss
	}
	listed, unlisted := newIssuer(), newIssuer()

	h, err := newWalletHandler(http.DefaultClient, nil, WalletIssuers{Trusted: listed, Unlisted: unlisted}, nil)
	if err != nil || h.w.Issuer != listed {
		t.Fatalf("a scenario that names no issuer must use the trusted one: %v", err)
	}
	for _, tc := range []struct {
		got    []string
		passed []bool
	}{
		{[]string{listed.KeyID()}, []bool{true, true}},
		{[]string{listed.KeyID(), unlisted.KeyID()}, []bool{true, false}},
		{nil, []bool{false, true}},
	} {
		h.asserts = nil
		h.assertTrustedAuthorities(tc.got)
		if len(h.asserts) != 2 || h.asserts[0].Passed != tc.passed[0] || h.asserts[1].Passed != tc.passed[1] {
			t.Errorf("trusted_authorities %v: %+v", tc.got, h.asserts)
		}
	}
}

func TestWalletHandlerPollBudget(t *testing.T) {
	h := newTestHandler(t, nil)
	h.answered = "openid4vp://?request_uri=x" // the wallet already answered this request
	step := esignet.WalletStep{DeepLink: h.answered, Actions: []string{wallet.ActionPoll}}
	for i := 0; i < walletMaxPolls; i++ {
		if a, _, err := h.WalletStep(context.Background(), step, func(result.HTTPCall) {}); err != nil || a != wallet.ActionPoll {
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
