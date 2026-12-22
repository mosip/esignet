package e2e

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Per-client protocol hardening (PKCE, PAR, DPoP) is enforced at authorize, /oauth2/par, token, and userinfo respectively.

// ClientConfig is the additionalConfig block a scenario's client is registered with; the zero value is unhardened.
type ClientConfig struct {
	RequirePKCE bool `json:"require_pkce"`
	RequirePAR  bool `json:"require_pushed_authorization_requests"`
	DPoPBound   bool `json:"dpop_bound_access_tokens"`
}

// additionalConfig renders the block for a client-registration request, or nil when nothing is switched on.
func (c ClientConfig) additionalConfig() map[string]any {
	if c == (ClientConfig{}) {
		return nil
	}
	// Every switch is sent explicitly, including false ones, so the report shows what the client is rather than an absence.
	return map[string]any{
		"require_pkce":                          c.RequirePKCE,
		"require_pushed_authorization_requests": c.RequirePAR,
		"dpop_bound_access_tokens":              c.DPoPBound,
	}
}

// key identifies the registered client this config needs; scenarios sharing a key share a client, which the order-dependent consent cases rely on.
func (c ClientConfig) key() string {
	return fmt.Sprintf("pkce=%t/par=%t/dpop=%t", c.RequirePKCE, c.RequirePAR, c.DPoPBound)
}

// label is the short human form used in report assertions and log lines.
func (c ClientConfig) label() string {
	var on []string
	if c.RequirePKCE {
		on = append(on, "pkce")
	}
	if c.RequirePAR {
		on = append(on, "par")
	}
	if c.DPoPBound {
		on = append(on, "dpop")
	}
	if len(on) == 0 {
		return "none"
	}
	return strings.Join(on, "+")
}

// PKCE methods a scenario can ask the relying party to use.
const (
	pkceS256  = "S256"
	pkcePlain = "plain"
	pkceNone  = "none"
)

// FlowSpec overrides what the relying party sends; unset fields follow the client config, letting a field be set against it for a negative case.
type FlowSpec struct {
	// UsePAR pushes the authorization request to /oauth2/par first and drives authorize with the returned request_uri.
	UsePAR *bool `json:"use_par"`

	// UseDPoP sends a DPoP proof at PAR, token and userinfo, and presents the access token with the DPoP scheme instead of Bearer.
	UseDPoP *bool `json:"use_dpop"`

	// PKCE is S256 (default), plain, or none.
	PKCE string `json:"pkce"`

	// DPoPKeyMismatch mints a second proof key for the token call so the code bound at authorize cannot be redeemed; only meaningful with DPoP on.
	DPoPKeyMismatch bool `json:"dpop_key_mismatch"`

	// BearerAtUserinfo presents a DPoP-bound token with the Bearer scheme, which a resource endpoint honouring the binding must refuse.
	BearerAtUserinfo bool `json:"bearer_at_userinfo"`

	// ExtraParams are added to the authorization request (query or PAR form); acr_values here replaces the client's registered ACRs on this request only.
	ExtraParams map[string]string `json:"extra_params"`

	// RequestObject sends the authorization parameters inside a request object (OIDC Core 6.1); "unsigned" (alg none) is the only form.
	RequestObject string `json:"request_object"`

	// CodeReuse redeems the authorization code a second time once the flow has completed; that second redemption must be refused.
	CodeReuse *CodeReuse `json:"code_reuse"`

	// UserinfoMethod is how the access token is presented at userinfo: get (default), post_header, or post_body.
	UserinfoMethod string `json:"userinfo_method"`

	// PromptNoneFollowup sends a second authorization with prompt=none in the same browser session once the flow has completed; it must be answered with a code and no login.
	PromptNoneFollowup bool `json:"prompt_none_followup"`
}

// CodeReuse configures the second redemption of an already redeemed authorization code.
type CodeReuse struct {
	// DelaySeconds is how long to wait after the first redemption before trying again.
	DelaySeconds int `json:"delay_seconds"`
}

// maxCodeReuseDelay bounds code_reuse.delay_seconds, so a typo cannot stall a run for hours.
const maxCodeReuseDelay = 300

// Request object forms a scenario can ask for.
const requestObjectUnsigned = "unsigned"

// Ways of presenting the access token at userinfo.
const (
	userinfoGet        = "get"         // GET, token in the Authorization header (RFC 6750 s2.1)
	userinfoPostHeader = "post_header" // POST, token in the Authorization header (RFC 6750 s2.1)
	userinfoPostBody   = "post_body"   // POST, token as the access_token form parameter (RFC 6750 s2.2)
)

// reservedAuthorizeParams are set by the harness itself; extra_params may not replace them, or a scenario could quietly break the flow it claims to test.
var reservedAuthorizeParams = []string{
	"response_type", "client_id", "redirect_uri", "scope", "state", "nonce",
	"code_challenge", "code_challenge_method", "claims", "request", "request_uri", "prompt",
}

// flowPlan is the resolved answer to "what does the RP do for this scenario".
type flowPlan struct {
	usePAR             bool
	useDPoP            bool
	pkce               string
	dpopKeyMismatch    bool
	bearerAtUserinfo   bool
	extraParams        map[string]string
	requestObject      bool
	codeReuse          bool
	codeReuseDelay     time.Duration
	userinfoMethod     string
	promptNoneFollowup bool
}

// resolveFlow derives what the RP does from the client config, then applies the scenario's explicit overrides.
func resolveFlow(cfg ClientConfig, f *FlowSpec) (flowPlan, error) {
	// PKCE defaults to on regardless of require_pkce: an unhardened client still accepts the S256 the harness always sends.
	plan := flowPlan{usePAR: cfg.RequirePAR, useDPoP: cfg.DPoPBound, pkce: pkceS256, userinfoMethod: userinfoGet}
	if f == nil {
		return plan, nil
	}
	if f.UsePAR != nil {
		plan.usePAR = *f.UsePAR
	}
	if f.UseDPoP != nil {
		plan.useDPoP = *f.UseDPoP
	}
	if f.PKCE != "" {
		switch strings.ToLower(f.PKCE) {
		case strings.ToLower(pkceS256):
			plan.pkce = pkceS256
		case pkcePlain:
			plan.pkce = pkcePlain
		case pkceNone:
			plan.pkce = pkceNone
		default:
			return plan, fmt.Errorf("flow.pkce %q is not one of S256, plain, none", f.PKCE)
		}
	}
	plan.dpopKeyMismatch = f.DPoPKeyMismatch
	plan.bearerAtUserinfo = f.BearerAtUserinfo

	for k := range f.ExtraParams {
		if slices.Contains(reservedAuthorizeParams, strings.ToLower(k)) {
			return plan, fmt.Errorf("flow.extra_params may not set %q: the harness sets it itself", k)
		}
	}
	plan.extraParams = f.ExtraParams

	switch strings.ToLower(strings.TrimSpace(f.RequestObject)) {
	case "":
	case requestObjectUnsigned:
		plan.requestObject = true
	default:
		return plan, fmt.Errorf("flow.request_object %q is not %q", f.RequestObject, requestObjectUnsigned)
	}

	if f.CodeReuse != nil {
		if f.CodeReuse.DelaySeconds < 0 || f.CodeReuse.DelaySeconds > maxCodeReuseDelay {
			return plan, fmt.Errorf("flow.code_reuse.delay_seconds %d is outside 0..%d", f.CodeReuse.DelaySeconds, maxCodeReuseDelay)
		}
		plan.codeReuse = true
		plan.codeReuseDelay = time.Duration(f.CodeReuse.DelaySeconds) * time.Second
	}

	switch m := strings.ToLower(strings.TrimSpace(f.UserinfoMethod)); m {
	case "":
	case userinfoGet, userinfoPostHeader, userinfoPostBody:
		plan.userinfoMethod = m
	default:
		return plan, fmt.Errorf("flow.userinfo_method %q is not one of %s, %s, %s", f.UserinfoMethod, userinfoGet, userinfoPostHeader, userinfoPostBody)
	}
	plan.promptNoneFollowup = f.PromptNoneFollowup

	// Combinations the harness cannot drive meaningfully are spec mistakes, refused before any login.
	switch {
	case plan.requestObject && plan.usePAR:
		return plan, fmt.Errorf("flow.request_object cannot be combined with PAR: the pushed request already carries the parameters")
	case plan.userinfoMethod == userinfoPostBody && plan.useDPoP && !plan.bearerAtUserinfo:
		return plan, fmt.Errorf("flow.userinfo_method %q sends a Bearer token in the body, which a DPoP-bound token cannot use", userinfoPostBody)
	case plan.promptNoneFollowup && (plan.usePAR || plan.useDPoP || plan.requestObject):
		return plan, fmt.Errorf("flow.prompt_none_followup is only supported on a plain flow (no PAR, DPoP or request object)")
	}
	return plan, nil
}

// label describes the plan for the report, so a row says what was actually driven rather than only what the client required.
func (p flowPlan) label() string {
	parts := []string{"pkce=" + p.pkce}
	if p.usePAR {
		parts = append(parts, "par")
	}
	if p.useDPoP {
		parts = append(parts, "dpop")
	}
	if p.dpopKeyMismatch {
		parts = append(parts, "dpop-key-mismatch")
	}
	if p.bearerAtUserinfo {
		parts = append(parts, "bearer-at-userinfo")
	}
	if p.requestObject {
		parts = append(parts, "request-object")
	}
	if p.codeReuse {
		parts = append(parts, fmt.Sprintf("code-reuse(%s)", p.codeReuseDelay))
	}
	if p.userinfoMethod != "" && p.userinfoMethod != userinfoGet {
		parts = append(parts, "userinfo="+p.userinfoMethod)
	}
	if p.promptNoneFollowup {
		parts = append(parts, "prompt-none-followup")
	}
	return strings.Join(parts, ",")
}
