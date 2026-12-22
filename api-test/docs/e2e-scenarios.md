# e2e scenario model

The `e2e` surface reads a scenario file, registers a throwaway OIDC client for each distinct client
configuration the scenarios ask for, then drives each scenario through the full relying-party
journey — optional `/oauth2/par` → `authorize` (PKCE) → login → `token` (`private_key_jwt`, with a
DPoP proof when the client is bound) → `userinfo` — and asserts the outcome.

One scenario file ships per plugin:

| Plugin | File |
|---|---|
| `mock` | `data/scenarios/e2e-scenarios.json` |
| `mosip` | `data/scenarios/e2e-scenarios-mosip.json` |
| `sunbird` | `data/scenarios/e2e-scenarios-sunbird.json` |

Selected by `e2e.spec`, or overridden for one run with `-spec`.

**Contents:** [File shape](#file-shape) · [Scenario fields](#scenario-fields) · [Filtering](#filtering) ·
[Protocol combinations](#protocol-combinations) · [OIDC conformance](#oidc-conformance-coverage) ·
[Introspection](#introspection-coverage) · [Consent](#consent-coverage) · [Captcha](#captcha-coverage) ·
[Linked wallet](#linked-wallet-coverage)

---

## File shape

```json
{
  "redirect_uri": "https://api-e2e.example.org/callback",
  "user_claims": ["name", "email", "phone_number", "gender", "birthdate"],
  "acr": ["mosip:idp:acr:generated-code", "mosip:idp:acr:password", "mosip:idp:acr:biometrics"],
  "scenarios": [
    { "name": "otp positive: userinfo returns sub", "auth_factor": "otp",
      "scopes": ["openid"], "expect_present": ["sub"] },

    { "name": "otp negative: wrong OTP is rejected", "auth_factor": "otp",
      "expect_login_failure": true, "credentials": { "otp": "000000" },
      "scopes": ["openid"] }
  ]
}
```

The top-level `user_claims` and `acr` define the client that gets registered; `scenarios` each drive
one authentication factor against it.

---

## Scenario fields

| Field | Meaning |
|---|---|
| `name` | Shown in the report; also what `include`/`exclude` match against |
| `auth_factor` | **Required.** `otp` \| `password` \| `bio` \| `kbi` \| `wallet` — selects the ACR at the login step |
| `acr` | Replaces the file's `acr` for this scenario: its client is registered with exactly these `authContextRefs` (a client of its own, shared only with scenarios naming the same set and `client_config`), and they are sent as `acr_values`. Keeps a method only some deployments support off the shared client — see [Linked wallet](#linked-wallet-coverage) |
| `wallet` | How the simulated wallet answers in a `wallet` scenario — see [Linked wallet](#linked-wallet-coverage) |
| `credentials` | Overrides the base identity answers for this scenario only. Keys: `username`, `password`, `biometric`, `otp`, `fullName`, `dob`, `captchaToken` |
| `omit_credentials` | Removes these keys (after `credentials` overrides are applied) from this scenario's answers, so no value at all is submitted. Not the same as overriding to `""` — a target that accepts any non-empty value would accept an empty string too |
| `expect_login_failure` | Negative case: **passes when the flow is correctly rejected**, fails if a bad credential or an unhardened request is wrongly accepted. Rejection anywhere in the chain counts, not only at login. Omitted means positive — the flow must complete |
| `expect_error_contains` | On a negative case, additionally requires the rejection message to contain this substring, so the case cannot pass on an unrelated failure. Ignored without `expect_login_failure` |
| `client_config` | The `additionalConfig` protocol switches the scenario's client is registered with — see [Protocol combinations](#protocol-combinations) |
| `flow` | Overrides what the relying party actually sends, independently of what the client requires — see [Protocol combinations](#protocol-combinations) |
| `scopes` | Scopes requested at `authorize` |
| `userinfo_claims` | Per-claim request object, e.g. `{"name": {"essential": true}}` |
| `expect_present` / `expect_absent` | Claims that must / must not come back from `userinfo` |
| `expect_values` | Exact claim values that must match |
| `introspect` | Introspection cases to run once the flow has completed — see [Introspection](#introspection-coverage) |
| `consent` | How to answer the consent step and what to assert — see below |
| `client_lifecycle` | Deactivates the scenario's client partway through the flow — see [Client status](#client-status-coverage) |
| `dedicated_client` | Registers a client for this scenario alone instead of reusing the pooled one, so the flow is shown to work for a second, independently registered client |
| `known_issue` | A reason string for an already-tracked environment gap. A **claim-assertion** failure or a **login** failure then lands in the **Known** bucket with that reason instead of Failed, leaving the exit code alone; the failing check is still shown. A scenario that starts passing is still reported as passed |
| `requires_credential` | Names an answer key (e.g. `password`) that must be non-empty, after `credentials` overrides are merged in, for the scenario to run at all. Left unconfigured on this deployment, the scenario is reported **SKIPPED** instead of attempting a login with no credential to use |

> **Scenarios for unavailable factors are kept and reported failed, deliberately** — unless marked
> otherwise. An ACR with no working credential on the target (`bio`, say, or `password` where the
> user is not seeded) stays in the file and is reported **FAILED** with a clear reason rather than
> quietly omitted, and goes green once real credentials exist. The two deliberate exceptions are
> `known_issue`, for a gap that is out of scope for now (kept visible in the Known bucket rather than
> Failed), and `requires_credential`, for a factor that legitimately varies by deployment (kept out of
> the Failed count as SKIPPED rather than failing every run that hasn't seeded it).

---

## Filtering

```jsonc
"e2e": {
  "spec": "data/scenarios/e2e-scenarios-mosip.json",
  "auth_factors": ["otp", "password"],   // only these factors
  "include": ["^otp positive"],          // regex on scenario name, OR-ed
  "exclude": ["bio"]                     // applied last, always wins
}
```

A filter matching zero scenarios is an **error**, not an empty run.

> **The consent scenarios are order-dependent.** Scenarios that name no `client_config` all share
> one registered client, so each successful login stores a consent record. The consent-reuse case
> asserts "no prompt" precisely because the identical-request case ran immediately before it.
> Narrowing a run with `include` so an earlier case is skipped can therefore break it. A build-time
> test enforces these invariants on the shipped files.

---

## Protocol combinations

eSignet exposes three protocol switches in a client's `additionalConfig`, enforced by the engine at
`authorize`, `/oauth2/par`, `token` and `userinfo` respectively:

| Switch | What the client then requires |
|---|---|
| `require_pkce` | A `code_challenge` on the authorization request, and `S256` — the `plain` method is refused |
| `require_pushed_authorization_requests` | The request pushed to `/oauth2/par` first; a direct `authorize` is refused |
| `dpop_bound_access_tokens` | A DPoP proof (RFC 9449) at `token`, and the resulting token presented with the `DPoP` scheme plus a fresh proof at `userinfo` |

A scenario declares the client it wants; the harness registers **one client per distinct
`client_config`**, on first use, and reuses it for every later scenario asking for the same one. A
scenario with no `client_config` gets the plain unhardened client — the same one it always got.

```jsonc
{ "name": "protocol positive: PKCE + PAR + DPoP completes to userinfo",
  "auth_factor": "otp",
  "client_config": {
    "require_pkce": true,
    "require_pushed_authorization_requests": true,
    "dpop_bound_access_tokens": true
  },
  "scopes": ["openid"], "expect_present": ["sub"] }
```

By default the relying party does whatever the client requires: it pushes when PAR is required,
proves possession when the client is DPoP-bound, and always sends `S256` PKCE. That is all a
**positive** combination case needs.

A **negative** case is written by making the RP disagree with the client, through `flow`:

| `flow` field | Effect |
|---|---|
| `use_par` | Force the push on or off, against what the client requires |
| `use_dpop` | Force proofs on or off |
| `pkce` | `S256` (default), `plain`, or `none` |
| `dpop_key_mismatch` | Redeem the code with a proof from a *different* key than the one bound at PAR |
| `bearer_at_userinfo` | Present a DPoP-bound token with the `Bearer` scheme |

`flow` has more fields, for the OIDC Core behaviours rather than the protocol switches: see
[OIDC conformance coverage](#oidc-conformance-coverage).

```jsonc
{ "name": "protocol negative: DPoP-bound client rejects a token call with no proof",
  "auth_factor": "otp",
  "client_config": { "dpop_bound_access_tokens": true },
  "flow": { "use_dpop": false },
  "expect_login_failure": true,
  "expect_error_contains": "token exchange failed",
  "scopes": ["openid"] }
```

Alongside the claim checks, these scenarios add protocol assertions to the report: the PAR
`request_uri` is in the RFC 9126 URN namespace, `token_type` comes back as `DPoP`, and the access
token's `cnf.jkt` is the thumbprint of the key that proved possession.

**What they need from the deployment.** PAR cases need discovery to advertise
`pushed_authorization_request_endpoint`; DPoP cases read `dpop_signing_alg_values_supported` and
sign with `PS256` or `RS256`, whichever it lists. A deployment advertising neither still runs every
other scenario — the affected ones fail with an explicit message rather than being skipped.

> **mosipid caveat.** With the `mosip` plugin, clients are registered through PMS `/oauth/client`,
> not eSignet client-mgmt. The harness sends `additionalConfig` on that request, but whether PMS
> forwards the switches to eSignet is PMS's call. If it drops them, the positives still pass (an
> unhardened client happily accepts a hardened flow) and the **negatives** are what expose it, by
> not being rejected.

Registration-side validation of these same keys — allowlisting, type checking, the update path — is
covered by the `api` surface in `additional-config.feature`, where no login is needed.

---

## OIDC conformance coverage

Some `oidcc-test-plan` modules are driven here instead of by the conformance suite
([mosip/esignet#2923](https://github.com/mosip/esignet/issues/2923), from #2846). The plugin configs
list them under the plan's `skip`, so the conformance section reports them as skipped and the e2e
section runs them. Each scenario name starts with the module it covers, for example
`oidcc-codereuse: …`, so `"include": ["^oidcc-"]` selects them all. A build-time test checks that
every shipped scenario file covers every module.

### ID token checks on every positive flow

Every flow that completes, `oidcc-*` or not, validates the ID token as OIDC Core 3.1.3.7 requires of a
relying party. It also checks that userinfo answers for the same subject (5.3.2):

| Assertion | Passes when |
|---|---|
| `id_token` | An ID token came back, for a request whose scopes include `openid` |
| `id_token signature` | It verifies against a key at discovery's `jwks_uri` (`RS256` or `PS256`) |
| `id_token iss` | It equals discovery's `issuer` |
| `id_token aud` | It is, or contains, the client id |
| `id_token exp` | It is in the future |
| `id_token iat` | It is present and no more than 60 seconds in the future |
| `id_token sub` | It is present |
| `id_token nonce echo` | It equals the `nonce` sent at authorize |
| `userinfo sub matches id_token sub` | userinfo's `sub` equals the ID token's |

### `flow` fields

| `flow` field | Effect |
|---|---|
| `extra_params` | Parameters added to the authorization request, whether it goes on the query or to `/oauth2/par`. `acr_values` here replaces the client's registered ACRs on this request only. The parameters the harness sets itself are refused: `response_type`, `client_id`, `redirect_uri`, `scope`, `state`, `nonce`, `code_challenge`, `code_challenge_method`, `claims`, `request`, `request_uri`, `prompt` |
| `request_object` | `unsigned`: every authorization parameter, `state` and `nonce` included, goes inside an `alg: none` request object (OIDC Core 6.1). The query keeps only `client_id`, `response_type`, `scope`, `redirect_uri` and `request`. Passes when the object is processed (`state` and `nonce` echoed, claims released) **or** refused with `request_not_supported`. Not with PAR |
| `code_reuse` | `{"delay_seconds": N}`: once the flow has completed, waits N seconds (0–300) and redeems the same code again. The second redemption must be answered with HTTP 400 and `invalid_grant`, with no `access_token` |
| `userinfo_method` | `get` (default) or `post_header`: the token in the `Authorization` header on a GET or a POST (RFC 6750 §2.1). `post_body`: the token as the `access_token` form parameter (§2.2), which eSignet does not support, so no shipped scenario uses it |
| `prompt_none_followup` | Once the flow has completed, sends a second authorize with `prompt=none` in the **same browser session**, then redeems the code it returns. Fails if the server asks for a login again. Plain flows only: no PAR, DPoP or request object |

`code_reuse` and `prompt_none_followup` run after a completed flow, so a scenario cannot combine them
with `expect_login_failure`.

### Module to scenario

| # (#2846) | Module | Scenario |
|---|---|---|
| 1 | `oidcc-server` | Plain flow, reported with the ID token checks above |
| 2 | `oidcc-claims-essential` | `userinfo_claims: {"name": {"essential": true}}` releases `name` |
| 3 | `oidcc-scope-email` | `email` scope releases `email` |
| 4 | `oidcc-scope-phone` | `phone` scope releases `phone_number` |
| 5 | `oidcc-scope-profile` | `profile` scope releases `name` |
| 6 | `oidcc-alternate-happy-flow` | `dedicated_client`: a second client completes the flow with `openid email phone` |
| 8 | `oidcc-prompt-none-logged-in` | `prompt_none_followup` (**known issue**, below) |
| 9 | `oidcc-claims-locales` | `extra_params: {"claims_locales": "se"}` |
| 14 | `oidcc-userinfo-get` | `userinfo_method: get` |
| 15 | `oidcc-userinfo-post-body` | **Not covered**, because it is unsupported (below). Stays in the conformance plan |
| 16 | `oidcc-userinfo-post-header` | `userinfo_method: post_header` |
| 17 | `oidcc-ensure-request-with-acr-values-succeeds` | `acr_values` names one registered ACR and one unregistered one |
| 18 | `oidcc-ensure-request-with-unknown-parameter-succeeds` | `extra_params: {"extra": "foobar"}` |
| 19 | `oidcc-ui-locales` | `extra_params: {"ui_locales": "se"}` |
| 22 | `oidcc-unsigned-request-object-supported-correctly-or-rejected-as-unsupported` | `request_object: unsigned` (**known issue**, below) |
| 23 | `oidcc-ensure-request-with-valid-pkce-succeeds` | `pkce: S256` on a client that does not require PKCE |
| 24 | `oidcc-codereuse` | `code_reuse: {"delay_seconds": 0}` |
| 25 | `oidcc-codereuse-30seconds` | `code_reuse: {"delay_seconds": 30}`. The code lifetime is 60 seconds from login, so the second redemption is refused for reuse, not for expiry |

### What eSignet does not support

These behaviours come from the embedded Thunder engine, and the scenarios report them as they are:

- **`prompt=none` (known issue).** eSignet keeps no login session. Thunder answers every `prompt=none`
  with `login_required`, so the follow-up fails and the scenario lands in the Known bucket.
- **Request objects (known issue).** Thunder ignores the `request` parameter. It neither processes the
  object nor refuses it with `request_not_supported`, and discovery does not advertise
  `request_parameter_supported`. The `state` sent only inside the object is lost, so the callback
  fails the state check and the scenario lands in the Known bucket.
- **The userinfo token in a form body (RFC 6750 §2.2).** Thunder reads the token only from the
  `Authorization` header and answers a body-only request with 401. #15 is therefore not automated.
- **Token revocation on code reuse.** A reused code is refused, but tokens issued from its first
  redemption are not revoked: eSignet does not enable Thunder's
  `oauth.revocation.token_family.on_code_replay`. OAuth only says SHOULD here, so the scenarios do not
  assert it.

---

## Introspection coverage

`/oauth2/introspect` (RFC 7662) answers *is this token still good, and what is it for*. It takes the
token as a form parameter, authenticates the caller with `private_key_jwt` exactly like `token`, and
returns `active` either way: a token it never issued is reported **inactive rather than as an
error**, and that answer carries no other metadata — otherwise introspection becomes an oracle for
guessed tokens (RFC 7662 §2.2, §4).

Reaching it needs a token the deployment actually issued, so the scenarios add `introspect` to a
flow that has already completed through `userinfo`. Each entry is one POST, and prefixes its own
assertions with its `name`, so a row says *which* case failed:

```json
{ "name": "introspection positive: an issued access token is reported active …",
  "auth_factor": "otp",
  "scopes": ["openid", "profile"],
  "expect_present": ["sub"],
  "introspect": [
    { "name": "access token with hint",
      "token": "access_token", "hint": "access_token",
      "expect_active": true,
      "expect_present": ["client_id", "sub", "scope", "iss", "exp", "iat"],
      "expect_values": { "client_id": "{{client_id}}", "sub": "{{sub}}" } }
  ]
}
```

| Field | Meaning |
|---|---|
| `name` | Labels the case in the report; defaults to `<token>/<client_auth>` |
| `token` | What is submitted: `access_token` (default) \| `id_token` \| `unissued` (a value this deployment never minted) \| `none` (the parameter is left out) |
| `hint` | `token_type_hint`. Omitted when empty — RFC 7662 §2.1 makes it an optimization the server may ignore, so a *mismatched* hint must still resolve the token |
| `client_auth` | `private_key_jwt` (default) \| `no_assertion` (a `client_id` alone) \| `wrong_key` (an assertion signed with a key the client never registered) \| `wrong_audience` (a correctly signed assertion made out to somebody else) |
| `expect_status` | HTTP status the call must answer with. Defaults to `200` |
| `expect_active` | Asserts the `active` member. Left unset, nothing is asserted about it — which is what an error case wants, since a 400/401 body has none |
| `expect_present` / `expect_absent` | Response members that must / must not be there |
| `expect_values` | Exact member values. Dotted paths work (`cnf.jkt`), and an array member matches when any element does (RFC 7662 lets `aud` be either) |
| `expect_error` | The OAuth `error` member a rejection must carry |

Four values are substituted from what the run obtained, since a spec file cannot know them ahead of
time: `{{client_id}}`, `{{issuer}}`, `{{sub}}` (the `id_token` subject) and `{{dpop_jkt}}` (the
thumbprint a DPoP-bound access token is bound to). One check is added rather than declared: an
`active` token whose `exp` is already in the past fails, because a resource server would otherwise
accept a token the authorization server considers dead.

The negatives are written by pointing one axis away from the positive — an unissued token behind
good client authentication, or a good token behind an assertion that does not verify. Client
authentication is checked **first**, so `wrong_key` and `wrong_audience` are refused before the
token is ever looked at.

**What it needs from the deployment.** Discovery must advertise `introspection_endpoint`; without it
the introspection scenarios fail with an explicit message and everything else still runs.

Endpoint-shape validation that needs no token — a request naming no client, a `client_id` with no
assertion, an unverifiable assertion, and the endpoint not being exposed over `GET` — is covered by
the `api` surface in `introspect.feature`, where no login is needed.

---

## Consent coverage

Consent is covered from two directions, split by what each surface can reach:

| What | Surface | Why there |
|---|---|---|
| Consent **behaviour** — prompt, reuse, re-prompt, deny | `e2e` | Needs a driven login flow |
| Consent **configuration** — `consent_expire_in_mins`, `purpose` validation | `api` (`consent-config.feature`) | Pure API calls, no session needed |

The `consent` block on an e2e scenario:

```jsonc
"consent": {
  "expect_prompt": "yes",     // "yes" | "no" | "" (no assertion)
  "deny": ["name"],           // withhold approval from these elements
  "deny_all": false           // ...or from every element offered
}
```

- `expect_prompt: "no"` asserts the server **skipped** the prompt because a stored consent record
  still covers the request.
- `deny` on an **optional** claim: login succeeds and the claim is withheld — pair it with
  `expect_absent`.
- `deny` on an **essential** claim (`userinfo_claims: {"name": {"essential": true}}`): the login is
  rejected with `essential_consent_denied` — pair it with `expect_login_failure: true`.
- A `deny` naming an element the prompt never offered is a **scenario error**, not a silent pass:
  otherwise the case would "prove" a claim was withheld that was never consent-gated.
- Consent expectations are asserted on the rejection path too, so a deny-essential case cannot pass
  merely because login failed for an unrelated reason.

Consent-record **expiry** re-prompting is not covered: it needs control over the deployment's
consent validity period, which the harness does not have.

---

## Client status coverage

A client's status is the operator's kill switch: `INACTIVE` is how a relying party that has been
retired, compromised or offboarded is taken out of service without deleting its record. That the
switch can be *thrown* is the api surface's business (`client-mgmt/client-status.feature`); whether
eSignet then *acts* on it is this surface's, because it takes a real client through real endpoints.

```jsonc
"client_lifecycle": {
  "deactivate": "before_authorize",  // before_authorize | after_authorize | after_token
  "reactivate": false                // set back to ACTIVE right after, before the flow continues
}
```

The stage names the door the client is standing at when the switch is flipped, and each asks a
different question:

| Stage | Question | Rejection expected at |
|---|---|---|
| `before_authorize` | May a deactivated client start an authorization at all? | `authorize`, or `par` for a PAR-required client |
| `after_authorize` | May a code issued while the client was active still be redeemed? | `token` |
| `after_token` | Does anything still consult client status once a token is issued? | nothing — see below |

They are separate scenarios rather than one switch because they fail differently — the first is a
check on a request, the second a check on a credential already issued — and a deployment could
plausibly have one without the other. Pair each with `expect_error_contains` naming the specific
call that must be the one to refuse: `"par failed"` and `"token exchange failed"` can only be
raised by that call itself, so their presence already proves rejection happened at that door and
nowhere earlier.

> **`after_token` ships with no scenario, on purpose.** The two stages above are enforceable because
> both `authorize` and `token` authenticate the *client* — deactivation is visible to them. `userinfo`
> authenticates only the bearer token and never looks at the client, so there is no point in that
> request at which an `INACTIVE` status could be noticed. Expecting a rejection there asserts
> something OAuth does not promise: an issued access token stays valid until it expires or is
> explicitly revoked (RFC 7009), and deactivating its client is neither. A scenario asserting
> otherwise was removed for that reason — it was reporting a spec-conformant response as a defect.
> The stage remains available for a deployment that has *chosen* to enforce status at userinfo and
> wants to prove it, which is a local policy claim rather than a protocol one.

`before_authorize` has no such call of its own — the whole `authorize → flow/execute → callback`
journey is one opaque `driver.Run`, and *any* failure inside it — a bad OTP, an unavailable
authentication factor, a transport error — surfaces as the same generic `"login flow failed: ..."`.
Asserting on that prefix alone proves nothing: a client wrongly let past authorize can still fail
the login for an unrelated reason and the scenario passes anyway, crediting enforcement that never
happened. Assert on `"login flow failed: authorize returned eSignet's error page"` instead — the
driver only produces that text when eSignet bounced the authorize hop to its own `/error` route
before login was ever reached (see `AuthorizeErrorCode` in `internal/esignet/driver.go`), so its
presence is what actually proves the rejection happened here and not somewhere downstream.

`reactivate` is the **positive control**: the same status writes run, the client ends up `ACTIVE`
again, and the flow must complete. A negative is only meaningful next to it — without the control,
a rejection could be the deactivation plumbing or the client itself rather than enforcement.

Two mechanics are worth knowing:

- **The client is dedicated, never pooled.** A scenario carrying `client_lifecycle` registers a
  client of its own. Deactivating a shared client would break every later scenario using that
  config, and would do so silently — they would simply stop being able to log in, for a reason none
  of them names.
- **Each status write is read back** from `GET /client-mgmt/client/{id}` and asserted, for every
  plugin including `mosip` (whose clients are registered through PMS, but whose eSignet record is
  what the engine actually resolves). A patch response that echoed `INACTIVE` over a record that
  stayed `ACTIVE` would otherwise leave every assertion below it testing an active client.

---

## Captcha coverage

Captcha rides on `credentials.captchaToken` rather than a field of its own. The base answers supply
a non-empty placeholder; a scenario overrides it:

```jsonc
{ "name": "captcha negative: an empty captcha token is rejected",
  "auth_factor": "otp", "expect_login_failure": true,
  "credentials": { "captchaToken": "" }, "scopes": ["openid"] }
```

An **empty** token is rejected before the service checks whether a validator is configured, so that
negative case is portable to any deployment. A **non-empty** token is accepted when no validator URL
is configured (the dev/test default) and validated for real when one is — so the positive case
asserts "accepted" only on the former.

There is deliberately **no `api`-surface captcha coverage**: captcha is a deployment-level setting
rather than per-client configuration, and it is only reachable as a flow input. A `/flow/execute`
call with a made-up `executionId` is rejected at the execution lookup before inputs are examined, so
a standalone "bad captcha token" API case would assert nothing. The same reasoning applies to
consent *behaviour*: both are wired as engine providers with no REST endpoint of their own.

---

## Linked wallet coverage

`auth_factor: "wallet"` drives the linked-wallet login (`mosip:idp:acr:linked-wallet`, OpenID4VP).
There is no wallet app in the loop: the harness plays it ([`internal/wallet`](../internal/wallet/),
standard library only). When `/flow/execute` shows the wallet step, the driver hands the deep link to
the wallet, which

1. fetches eSignet's signed request object (`GET` or `POST /openid4vp/request`, as the link's
   `request_uri_method` says, unless the scenario overrides it) and checks its `typ`, `x5c` signature,
   `client_id` and expiry, and after a `POST` that its own `wallet_nonce` is echoed;
2. issues itself an SD-JWT VC (`dc+sd-jwt`) from the configured trusted issuer, or else a fresh
   **self-signed issuer**, holding the claims the
   request's DCQL query asks for — by default `uin` = `esignet.identity.individual_id`;
3. presents it, disclosing only the requested claims, with a key-binding JWT over the request's
   `nonce` and `client_id`;
4. encrypts the response (`direct_post.jwt`: ECDH-ES + AES-GCM) and posts it to `/openid4vp/response`;
5. plays the `/user-code` page: posts the `response_code` from the redirect to
   `/openid4vp/response-code`, with the login browser's binding (same device) or without it
   (other device, which issues a user code the driver then types in).

The driver keeps polling the wallet step until the flow moves on (consent, or `COMPLETE`).

```jsonc
{ "name": "wallet positive: other-device login is confirmed with the user code",
  "auth_factor": "wallet",
  "acr": ["mosip:idp:acr:linked-wallet"],
  "wallet": { "device": "other" },
  "scopes": ["openid"], "expect_present": ["sub"] }
```

| `wallet` field | Meaning |
|---|---|
| `device` | `same` (default): the user comes back to the login browser, whose binding completes the login. `other`: the login browser is asked for the user code |
| `request_uri_method` | `get` or `post`: fetch the request object with this method instead of the deep link's. eSignet serves both, but its deep link names only one (`MOSIP_ESIGNET_OPENID4VP_REQUEST_URI_METHOD`), so one scenario pins each |
| `issuer` | Who issues the credential: `trusted`, `trusted_chain` (certified by the trusted issuer through an intermediate CA), `unlisted` or `unknown` (fresh self-signed); see [Trusted issuers](#trusted-issuers). Default: the configured trusted issuer, or else a fresh self-signed one |
| `decline` | The wallet refuses (`error=access_denied`) |
| `user_code` | Typed instead of the issued code (`device: "other"` only) — a wrong-code case |
| `subject_claim` | The claim (dotted path) the verifier identifies the holder by; the wallet puts the configured individual id there. Default: the single claim the request's DCQL query asks for, so it follows the deployment's verifier configuration. Required when the query asks for more than one claim |
| `subject` | Value for the subject claim instead of the configured individual id (e.g. an unknown individual) |
| `claims` | Other holder claims; a value here for the subject claim overrides `subject` and the individual id |
| `faults` | One protocol rule the wallet breaks: `wrong_nonce`, `wrong_audience`, `no_key_binding`, `stale_key_binding_seconds`, `bad_issuer_signature`, `bad_key_binding_signature`, `wrong_vct`, `extra_disclosures`, `omit_claims`, `wrong_credential_id`, `wrong_state`, `unencrypted` |
| `expect_verifier_error` | The code `/openid4vp/response` must reject the presentation with (e.g. `EUDI-1003`); without it the presentation must be accepted |

The wallet's checks land in the report's Validation tab as assertions (request object signature,
presentation accepted or rejected with the expected code), and its HTTP calls sit in the trace
between the flow calls around them.

**Why each scenario names its own `acr`.** eSignet refuses to register a client with an ACR it has
no mapping for. Adding `linked-wallet` to the file's `acr` would put it on the shared client, and a
deployment without wallet support would then block every scenario in the file. With its own `acr`,
a wallet scenario gets a client registered with `linked-wallet` only — and, that being the only ACR
requested, eSignet opens straight on the wallet step.

**Error codes are asserted here, unlike elsewhere.** The negatives use `expect_error_contains` with
eSignet's codes — `FET-1079` (presentation or holder rejected), `FET-1121` (wrong user code) — and
`expect_verifier_error` with `EUDI-1003`. These are the documented contract of the wallet endpoints
(`docs/esignet-openapi.yaml`), and the only way to tell a rejected presentation from a rejected holder:
*"a valid credential for an unknown individual"* is accepted by `/openid4vp/response` and then
refused by the authn provider, which also ends in `FET-1079`.

#### Trusted issuers

Scenarios that set `wallet.issuer` test `verifier_client_config.trusted_issuers`: a credential signed by
the listed certificate, or chaining to it, is accepted; one from an unknown issuer, or from a CA that is
in eSignet's trusted issuer directory but not in the row, is rejected with `EUDI-1003`. Each also checks
that the request's `trusted_authorities` names the listed issuer and not the unlisted one.

They run only when the config names the issuers' key files, and are otherwise reported as skipped:

| Config key | Issuer |
|---|---|
| `e2e.wallet.trusted_issuer_file` | Listed in the wallet row. Set it only when the row enforces trusted issuers. Every wallet scenario then uses this issuer by default |
| `e2e.wallet.unlisted_issuer_file` | In the trusted issuer directory, but not in the row |

Each file is PEM: a P-256 PKCS#8 private key and its self-signed `CA:TRUE` certificate with a URI SAN.
The CI stack generates both each time it starts from empty volumes, with
[`docker-compose/ci/init-wallet-issuers.sh`](../../docker-compose/ci/init-wallet-issuers.sh), so no private key is committed.

**What the target needs.**

- A verifier configuration that accepts the harness's credential: either trusted-issuer checks off, or
  the harness given an issuer the wallet row lists (see [Trusted issuers](#trusted-issuers)). The DCQL query decides which claims the
  wallet presents; the subject claim (whatever the verifier's DCQL query asks for, e.g. `personal_administrative_number`) must hold an individual the ID system knows.
- An authn provider that accepts wallet credentials — the `mock` provider with mock-identity-system
  (`kyc-auth` `tokens`). So wallet scenarios ship in the `mock` file only.
- `esignet.identity.individual_id` seeded in that mock-identity-system. The repo's compose stacks
  (`docker-compose/init.sql`, `ci/init.sql`) seed `1774231323`; `config.mock.json` ships
  `1774231388`, the shared deployment's identity, so for a local stack set
  `"esignet": {"identity": {"individual_id": "1774231323"}}` in `config.local.json`.

