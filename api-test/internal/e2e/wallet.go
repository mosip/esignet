package e2e

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mosip/esignet/api-test/internal/esignet"
	"github.com/mosip/esignet/api-test/internal/result"
	"github.com/mosip/esignet/api-test/internal/wallet"
)

// WalletSpec is how the simulated wallet answers in an auth_factor "wallet" (linked-wallet,
// OpenID4VP) scenario. The zero value is a well-behaved wallet on the login browser's device.
type WalletSpec struct {
	// Device is where the wallet ran: "same" (default) — the user comes back to the login browser,
	// which proves it with its binding — or "other": the login browser asks for the user code the
	// wallet device shows.
	Device string `json:"device"`
	// Decline makes the wallet refuse to present (error=access_denied).
	Decline bool `json:"decline"`
	// UserCode is typed into the login browser instead of the issued code (device "other" only),
	// for a wrong-code case.
	UserCode string `json:"user_code"`
	// SubjectClaim is the claim (dotted path) the verifier identifies the holder by; the wallet
	// puts the configured individual id there. Empty means the one claim the request's DCQL query
	// asks for, so it follows the deployment's verifier configuration; a query asking for several
	// claims needs it set.
	SubjectClaim string `json:"subject_claim"`
	// Subject is put in the subject claim instead of the configured individual id, e.g. an
	// individual the ID system does not know.
	Subject string `json:"subject"`
	// Claims are the holder's claims, added to the subject claim (a value here for the subject
	// claim overrides the configured individual id). The wallet presents the ones the request asks
	// for.
	Claims map[string]any `json:"claims"`
	// Faults make the wallet break one protocol rule.
	Faults WalletFaults `json:"faults"`
	// ExpectVerifierError, when set, is the error code eSignet must reject the wallet's response
	// with (e.g. EUDI-1003); otherwise the response must be accepted.
	ExpectVerifierError string `json:"expect_verifier_error"`
}

// WalletFaults mirror wallet.Faults in the scenario JSON.
type WalletFaults struct {
	WrongNonce             bool     `json:"wrong_nonce"`
	WrongAudience          bool     `json:"wrong_audience"`
	NoKeyBinding           bool     `json:"no_key_binding"`
	StaleKeyBindingSeconds int      `json:"stale_key_binding_seconds"`
	BadIssuerSignature     bool     `json:"bad_issuer_signature"`
	BadKeyBindingSignature bool     `json:"bad_key_binding_signature"`
	WrongVCT               string   `json:"wrong_vct"`
	ExtraDisclosures       []string `json:"extra_disclosures"`
	OmitClaims             []string `json:"omit_claims"`
	WrongCredentialID      bool     `json:"wrong_credential_id"`
	WrongState             bool     `json:"wrong_state"`
	Unencrypted            bool     `json:"unencrypted"`
}

func (f WalletFaults) toWallet() wallet.Faults {
	return wallet.Faults{
		WrongNonce: f.WrongNonce, WrongAudience: f.WrongAudience, NoKeyBinding: f.NoKeyBinding,
		StaleKeyBinding:    time.Duration(f.StaleKeyBindingSeconds) * time.Second,
		BadIssuerSignature: f.BadIssuerSignature, BadKeyBindingSignature: f.BadKeyBindingSignature,
		WrongVCT: f.WrongVCT, ExtraDisclosures: f.ExtraDisclosures, OmitClaims: f.OmitClaims,
		WrongCredentialID: f.WrongCredentialID, WrongState: f.WrongState, Unencrypted: f.Unencrypted,
	}
}

func (s *WalletSpec) validate() string {
	if s == nil {
		return ""
	}
	switch s.Device {
	case "", "same", "other":
	default:
		return fmt.Sprintf("wallet.device %q, want same or other", s.Device)
	}
	if s.UserCode != "" && s.Device != "other" {
		return "wallet.user_code needs wallet.device \"other\": only the other-device path asks for a user code"
	}
	if s.Decline && (s.ExpectVerifierError != "" || !s.Faults.isZero()) {
		return "wallet.decline sends no presentation, so it cannot be combined with faults or expect_verifier_error"
	}
	return ""
}

func (f WalletFaults) isZero() bool {
	return !f.WrongNonce && !f.WrongAudience && !f.NoKeyBinding && f.StaleKeyBindingSeconds == 0 &&
		!f.BadIssuerSignature && !f.BadKeyBindingSignature && f.WrongVCT == "" && len(f.ExtraDisclosures) == 0 &&
		len(f.OmitClaims) == 0 && !f.WrongCredentialID && !f.WrongState && !f.Unencrypted
}

// isWalletFactor reports whether an auth_factor names the linked wallet.
func isWalletFactor(factor string) bool {
	return slices.Equal(esignet.AuthFactorTokens(factor), []string{"wallet"})
}

const (
	// walletPollInterval and walletMaxPolls bound how long the login browser waits for the wallet.
	// eSignet records the wallet's answer before replying to it, so a well-behaved run needs no
	// repeat poll; the budget only absorbs a slow store.
	walletPollInterval = 500 * time.Millisecond
	walletMaxPolls     = 10
)

// walletHandler plays the user's wallet (and eSignet's /user-code page) for one scenario.
type walletHandler struct {
	spec         WalletSpec
	w            *wallet.Wallet
	holder       map[string]any
	individualID string

	answered string // deep link the wallet has already answered
	userCode string // issued on the other-device path
	polls    int
	asserts  []result.Assertion
	sleep    func(context.Context, time.Duration) error
}

// newWalletHandler builds the wallet for a scenario. The holder starts with the scenario's claims;
// the configured individual id goes into the subject claim once the request shows which claim that
// is (see bindSubject).
func newWalletHandler(client *http.Client, spec *WalletSpec, answers map[string]string) (*walletHandler, error) {
	s := WalletSpec{}
	if spec != nil {
		s = *spec
	}
	issuer, err := wallet.NewSelfSignedIssuer("https://wallet-issuer.api-test.invalid")
	if err != nil {
		return nil, err
	}
	w, err := wallet.New(client, issuer)
	if err != nil {
		return nil, err
	}
	holder := map[string]any{}
	maps.Copy(holder, s.Claims)
	return &walletHandler{spec: s, w: w, holder: holder, individualID: answers[esignet.Normalize("individualId")], sleep: sleepCtx}, nil
}

// bindSubject puts the configured individual id into the holder's subject claim: spec.SubjectClaim,
// or else the single claim the request asks for. The verifier's DCQL query is deployment
// configuration (eSignet's dummy verifier asks for personal_administrative_number), so the claim
// name is read from the request rather than assumed. A value the scenario set for that claim wins.
func (h *walletHandler) bindSubject(req *wallet.Request) error {
	subject := h.spec.SubjectClaim
	if subject == "" {
		requested, err := req.RequestedClaims()
		if err != nil {
			return err
		}
		if len(requested) != 1 {
			return fmt.Errorf("the request asks for claims %v; set wallet.subject_claim to name the one that identifies the holder", requested)
		}
		subject = requested[0]
	}
	if wallet.HasClaim(h.holder, subject) {
		return nil
	}
	id := h.spec.Subject
	if id == "" {
		id = h.individualID
	}
	if id == "" {
		return fmt.Errorf("no individual id configured for the wallet's subject claim %q", subject)
	}
	wallet.SetClaim(h.holder, subject, id)
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// WalletStep implements esignet.WalletHandler.
func (h *walletHandler) WalletStep(ctx context.Context, step esignet.WalletStep, record func(result.HTTPCall)) (string, map[string]string, error) {
	h.w.Record = record

	if step.UserCodeRequired {
		code := h.userCode
		if h.spec.UserCode != "" {
			code = h.spec.UserCode
		}
		if code == "" {
			return "", nil, errors.New("the flow asks for a user code, but the response-code exchange issued none")
		}
		action, err := pickAction(step.Actions, "confirm")
		return action, map[string]string{"user_code": code}, err
	}

	poll, err := pickAction(step.Actions, "poll")
	if err != nil {
		return "", nil, err
	}
	if step.DeepLink == "" {
		return "", nil, errors.New("wallet step without a deep link (openid4vpWalletUri)")
	}
	if step.DeepLink == h.answered {
		// Still waiting on eSignet to pick up the wallet's answer.
		h.polls++
		if h.polls > walletMaxPolls {
			return "", nil, fmt.Errorf("wallet step still pending after %d polls", walletMaxPolls)
		}
		return poll, nil, h.sleep(ctx, walletPollInterval)
	}
	h.answered = step.DeepLink
	if err := h.answer(ctx, step); err != nil {
		return "", nil, err
	}
	return poll, nil, nil
}

// answer is the wallet's whole turn: fetch the request, present (or decline), then follow the
// redirect to the /user-code page if eSignet returns one.
func (h *walletHandler) answer(ctx context.Context, step esignet.WalletStep) error {
	dl, err := wallet.ParseDeepLink(step.DeepLink)
	if err != nil {
		return err
	}
	req, err := h.w.FetchRequest(ctx, dl)
	if err != nil {
		return fmt.Errorf("fetch request object: %w", err)
	}
	h.asserts = append(h.asserts, result.Assertion{
		Field: "wallet: request object signed (x5c)", Expected: "verified",
		Actual: map[bool]string{true: "verified", false: "no x5c to verify"}[req.SignatureVerified], Passed: req.SignatureVerified,
	})

	if h.spec.Decline {
		return h.w.Decline(ctx, req, "access_denied", "api-test: user declined")
	}

	if err := h.bindSubject(req); err != nil {
		return fmt.Errorf("wallet subject claim: %w", err)
	}
	pres, perr := h.w.Present(ctx, req, h.holder, h.spec.Faults.toWallet())
	var se *wallet.ServerError
	switch {
	case perr != nil && !errors.As(perr, &se):
		return fmt.Errorf("present credential: %w", perr) // the wallet itself failed, not eSignet
	case h.spec.ExpectVerifierError != "":
		actual := "accepted"
		if se != nil {
			actual = "rejected: " + se.Error()
		}
		h.asserts = append(h.asserts, result.Assertion{
			Field: "wallet: presentation", Expected: "rejected with " + h.spec.ExpectVerifierError,
			Actual: actual, Passed: se != nil && se.Code == h.spec.ExpectVerifierError,
		})
		return nil // a real wallet stops here; the login browser's next poll shows the outcome
	case se != nil:
		h.asserts = append(h.asserts, result.Assertion{
			Field: "wallet: presentation", Expected: "accepted", Actual: "rejected: " + se.Error(),
		})
		return nil
	}
	h.asserts = append(h.asserts, result.Assertion{
		Field: "wallet: presentation", Expected: "accepted", Actual: "accepted (disclosed " + strings.Join(pres.Disclosed, ", ") + ")", Passed: true,
	})

	if pres.ResponseCode == "" {
		return nil // no user-code confirmation configured: the next poll completes the login
	}
	binding := step.Binding
	if h.spec.Device == "other" {
		binding = "" // the /user-code page opens on the wallet device, which never saw the binding
	}
	ex, err := h.w.ExchangeResponseCode(ctx, req, pres.ResponseCode, binding)
	if err != nil {
		return fmt.Errorf("response code exchange: %w", err)
	}
	h.userCode = ex.UserCode
	return nil
}

// assertions are the wallet-side protocol checks, for the report.
func (h *walletHandler) assertions() []result.Assertion { return h.asserts }

// pickAction returns the offered action whose ref contains token (refs are flow-definition
// specific; flow-esignet.yaml uses action_wallet_poll and action_wallet_confirm).
func pickAction(actions []string, token string) (string, error) {
	for _, a := range actions {
		if strings.Contains(strings.ToLower(a), token) {
			return a, nil
		}
	}
	return "", fmt.Errorf("wallet step offers no %q action (have %v)", token, actions)
}
