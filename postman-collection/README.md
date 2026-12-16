# Postman — eSignet flows

Postman collection for manually testing the APIs of a running [esignet-service](../esignet-service/README.md) instance.

For API documentation and relying party integration, see the [`docs`](../docs) folder.

All OAuth clients are **confidential** and must use `clientAuthMethods: ["private_key_jwt"]` at registration. Public clients (`none`) are not supported.

Variable names follow the standard eSignet Postman convention (snake_case: `baseUrl`, `client_id`, `client_private_key`, `redirect_uri`, `code`, `access_token`, `dpop_*`, …).

## Files

| File | Purpose |
|------|---------|
| `Go-eSignet (local).postman_environment.json` | Environment variables (`baseUrl`, audiences, credentials, runtime tokens/keys) |
| `Go-eSignet.postman_collection.json` | The collection: client management + mock identity creation + a single FAPI2.0 (PAR + DPoP) flow covering OTP, password, Sunbird KBI and linked-wallet (OpenID4VP) authentication + Sunbird registry CRUD |

## Quick start

1. Start the server with `MOSIP_ESIGNET_HOST` matching `baseUrl` in the environment (default `http://localhost:8088`). See [esignet-service/README.md](../esignet-service/README.md) for build and run steps.
2. In Postman, import **both** files (environment first, then collection).
3. Select the **Go-eSignet (local)** environment.
4. Run **Client Management → Create client** once, with `authContextRefs` covering the authentication method you want to exercise.
5. Run the **FAPI2.0 flow** folder top to bottom, running only the `Flow execute` step(s) matching the ACR the server actually offered (see [FAPI2.0 flow](#fapi20-flow) below) — and **Sunbird Registry → Create Policy (Identity)** first if you're testing the KBI branch.

No external script or manually-generated key is needed: **Create client**'s pre-request script generates a fresh RSA key pair and `client_id` entirely inside Postman (`crypto.subtle`) and stores them in `client_private_key` / `client_public_key` / `client_id`. Every later request in the flow folder signs with that same private key.

## Folders

### Client Management

`POST/GET/PUT /client-mgmt/client`. Run **Create client** first — its pre-request script generates the RSA key and `client_id` used by the flow folder. In the **Create client** body:

- `additionalConfig`: `require_pushed_authorization_requests: true` and `dpop_bound_access_tokens: true` — required for the FAPI2.0 flow folder.
- `authContextRefs` defaults to `["mosip:idp:acr:generated-code", "mosip:idp:acr:password", "mosip:idp:acr:biometrics"]` (OTP + password branches). To exercise the Sunbird KBI branch, add `"mosip:idp:acr:knowledge"`; for the linked-wallet branch, add `"mosip:idp:acr:linked-wallet"`.

If scope enforcement is enabled server-side (see `esignet-service`'s `security_config`), set `client_mgmt_token` to a valid Bearer JWT first; otherwise leave it empty. **Get Auth token** fetches one for you: it posts a `client_credentials` grant to `{{iam_url}}/auth/realms/mosip/protocol/openid-connect/token` and stores the `access_token` in `client_mgmt_token`. Set `iam_url` in the environment and fill in `client_id` / `client_secret` in that request's body — they ship blank.

### User Mgmt

`POST /v1/mock-identity-system/identity` against a running [esignet-mock-services](https://github.com/mosip/esignet-mock-services) instance — only relevant when `MOSIP_ESIGNET_AUTHN_PROVIDER=mock` (the `.env.example` default). Run **User Mgmt → Mock → Create User** before the FAPI2.0 flow's OTP or password branch to seed an identity the mock provider can authenticate.

Its pre-request script fills in `individual_id` (random UIN) and `password` (`Mosip@123`) only if they're still empty, so it won't clobber values you've already set — the created identity always matches what the flow later submits. The mock provider issues a fixed test OTP itself, so `otp` doesn't need to be set here. Requires `mock_identity_system_url` reachable (defaults to `http://localhost:8082`, matching `MOSIP_ESIGNET_MOCK_DOMAIN_URL`).

### FAPI2.0 flow

Pushed Authorization Requests + DPoP-bound tokens wrap all three authentication methods (OTP, password, Sunbird KBI) in one folder:

Initiate PAR → Initiate Authorization → Flow meta → Flow execute — start → Flow execute — select acr → **one matching branch** → Flow execute — consent → Auth callback → Exchange Code for Token → Exchange Token for Userinfo

**select acr** advances past the ACR-selection screen automatically (it re-submits whatever action the server just offered). What comes next depends on the ACR the client actually selected — run only the matching branch and skip the others:

| ACR | Branch |
|-----|--------|
| `mosip:idp:acr:generated-code` (OTP) | Flow execute — enter uin → Flow execute — enter OTP |
| `mosip:idp:acr:password` | Flow execute — enter uin → Flow execute — enter password |
| `mosip:idp:acr:knowledge` (Sunbird KBI) | Flow execute — sunbird KBI (single step; needs an identity seeded by **Sunbird Registry → Create Policy (Identity)** first) |
| `mosip:idp:acr:linked-wallet` (OpenID4VP) | Run **Flow execute — select wallet** *instead of* select acr, then the wallet steps — see [Linked-wallet branch](#linked-wallet-branch-openid4vp) |

The PAR request generates a fresh DPoP key pair (`dpop_*` variables) and reuses it for the token and userinfo DPoP proofs — DPoP applies to every branch, including Sunbird KBI. `Flow meta` is keyed by `client_id` (not a separate application id). `Flow execute — enter uin` submits a hardcoded placeholder captcha token (`test-captcha-token`) alongside `individual_id`; this only works if the server's captcha check accepts/skips it in your environment. Requires the server's Redis to be **6.2+** (PAR uses `GETDEL`).

**Server requirements:** client registered with `require_pushed_authorization_requests: true` and `dpop_bound_access_tokens: true` (see Client Management above). Set `individual_id` and `otp` (OTP branch) or `individual_id` and `password` (password branch) in the environment before running.

For the OTP/password branches, the server's `MOSIP_ESIGNET_AUTHN_PROVIDER` must match how the identity was seeded: `mock` (the `.env.example` default) if you seeded it with **User Mgmt → Mock → Create User**, or `mosip` with MOSIP variables configured (see `esignet-service/.env.example`) if you're testing against a real MOSIP identity system — the `mosip` provider does not use the mock identity service, so an identity seeded via User Mgmt won't authenticate against it.

#### Linked-wallet branch (OpenID4VP)

Flow execute — select wallet → Wallet — get request object → (Wallet — get request object (POST) → Wallet — get request object (POST, invalid metadata)) → Wallet — submit VP response → Wallet — exchange response code → Flow execute — wallet poll → (Flow execute — wallet user code) → Flow execute — consent → …

If `mosip:idp:acr:linked-wallet` is the client's **only** ACR, the engine skips the ACR screen and **Flow execute — start** already lands on the wallet step. Skip **select wallet** and run **Flow execute — wallet poll** first instead; it stores the same QR data.

| Step | Plays the part of | What it checks / stores |
|------|-------------------|-------------------------|
| **Flow execute — select wallet** | Login UI, user picks *Wallet* (`acr_wallet`) | QR data in `data.additionalData`; stores `wallet_request_uri`, `wallet_state`, `wallet_binding`, and `wallet_deep_link` (the QR payload, also logged to the console) |
| **Wallet — get request object** | Wallet, after scanning the QR | `GET /openid4vp/request`: signed JAR with `response_type=vp_token`, `response_uri`, `nonce`, `dcql_query`, matching `state`; stores `wallet_nonce` |
| **Wallet — get request object (POST)** | Wallet, when the deep link says `request_uri_method=post` | `POST /openid4vp/request` with `wallet_metadata` and a fresh `wallet_nonce` form field: same checks as the GET, plus the wallet's nonce echoed in the `wallet_nonce` claim. The endpoint serves both methods, whichever one the deep link names |
| **Wallet — get request object (POST, invalid metadata)** | Misbehaving wallet | `wallet_metadata` that is not a JSON object is rejected with 400 `EUDI-1001`; the pending request is unaffected |
| **Wallet — submit VP response** | Wallet, posting the presentation | `POST /openid4vp/response` with `response={{wallet_vp_response}}`; stores `wallet_response_code` from the `redirect_uri` fragment. **Skipped unless `wallet_vp_response` is set** |
| **Wallet — decline (negative)** | Wallet, user refuses | `POST /openid4vp/response` with `error=access_denied`. **Opt-in: set `wallet_decline=true`**; the next poll must end with `FET-1079` |
| **Wallet — exchange response code** | eSignet `/user-code` page | `POST /openid4vp/response-code`. With `wallet_binding` (same device) the request completes; clear `wallet_binding` to get a `user_code` (cross device), stored in `wallet_user_code`. Skipped unless `wallet_response_code` is set |
| **Flow execute — wallet poll** | Login UI polling | Re-send until the flow leaves the wallet step (normally to consent); hands `action_ref` to **Flow execute — consent** |
| **Flow execute — wallet user code** | User typing the code from the wallet | `action_wallet_confirm` with `user_code`. Skipped unless `wallet_user_code` is set |

Postman cannot act as the wallet itself: the response is an SD-JWT VC with a holder key-binding JWT over `wallet_nonce`, encrypted (JWE, `direct_post.jwt`) to the key in the request object. Two ways to finish the branch:

- **Test wallet / tool**: generate the encrypted response for the current request object and paste it into `wallet_vp_response`, then run the remaining steps.
- **Real wallet**: open `wallet_deep_link` (or a QR code of it) on the wallet device and present a credential. The wallet then opens `…/user-code?state=…#response_code=…`; copy the `response_code` into `wallet_response_code` and continue from **Wallet — exchange response code**.

Without either, the branch still exercises **select wallet**, **get request object** (GET and POST), **wallet poll** (which keeps returning the QR data) and the opt-in decline test.

**Server requirements:** the client's `authContextRefs` includes `mosip:idp:acr:linked-wallet`, and the verifier configuration (`VCVerifierClientConfigProvider`) knows the `presentation_definition_id` of the flow's `openid4vp_verify` node.

### Sunbird Registry

CRUD against the Sunbird registry (Insurance schema) used by the FAPI2.0 flow's Sunbird KBI branch: `Create Policy (Identity)` → `Get Policy` → `Search Policy` → `Delete Policy`.

Run **Create Policy (Identity)** first — its pre-request script generates a random identity (name/DOB/policy number) and stores it as `sunbird_individual_id` / `sunbird_full_name` / `sunbird_dob`, dedicated variables so they never clobber the MOSIP `individual_id` used by the OTP/password branches. **Delete Policy** is opt-in: it's skipped unless `sunbird_cleanup` is set to `true`, so a top-to-bottom "Run collection" doesn't delete the seeded record before the Sunbird KBI branch consumes it — run it manually, after KBI. Requires `sunbird_url` reachable.

## Audiences (editable from the environment)

The `aud` of each `private_key_jwt` client assertion is read from environment variables — change them here to test, instead of editing pre-request scripts. Each falls back to `{{baseUrl}}` (the issuer) if left empty. The DPoP `htu` for each request is always derived from `{{baseUrl}}` and is not controlled by these variables.

> The server requires `client_assertion` `aud` to equal the **issuer** — `{{baseUrl}}` — not the individual endpoint URL. Any endpoint-URL value is rejected with `invalid_client`.

| Variable | Default | Drives |
|----------|---------|--------|
| `audience` | `{{baseUrl}}` (issuer) | token `client_assertion` `aud` |
| `par_audience` | `{{baseUrl}}` (issuer) | PAR `par_client_assertion` `aud` |
| `introspect_audience` | `{{baseUrl}}` (issuer) | introspect `client_assertion` `aud` |

> **Strict FAPI 2.0:** If you change `baseUrl`, set each audience variable to the **resolved issuer URL** (e.g. `https://esignet.example.com`) — do not enter the literal `{{baseUrl}}` template string, as Postman will not expand it inside a variable value. Clearing a variable reverts to the collection fallback, which resolves `{{baseUrl}}` automatically. DPoP `htu` values are always `{{baseUrl}}/oauth2/<endpoint>` and update automatically with `baseUrl`.

## The two client assertions (collection variables)

The `private_key_jwt` signed for the token request and the one signed for PAR are **separate** values, so they can never be confused:

| Collection variable | Signed by | Sent as `client_assertion` at |
|---------------------|-----------|-------------------------------|
| `client_assertion` | **Exchange Code for Token**'s own pre-request script (PS256) | `/oauth2/token` |
| `par_client_assertion` | **Initiate PAR**'s own pre-request script (PS256) | `/oauth2/par` |

Both are stored as **collection variables** (not environment) and regenerated on every run — they are transient signing artifacts. Do not confuse either with `assertion`, which is the **flow assertion** returned by `/flow/execute` on `COMPLETE` and submitted to `/oauth2/auth/callback`.

## Environment variables

| Variable | Used by | Notes |
|----------|---------|-------|
| `baseUrl` | All | Base URL; must match `MOSIP_ESIGNET_HOST` |
| `audience`, `par_audience`, `introspect_audience` | FAPI2.0 flow | Client-assertion `aud` (must equal the issuer) — see [Audiences](#audiences-editable-from-the-environment) |
| `scope`, `redirect_uri` | FAPI2.0 flow | OAuth parameters |
| `relying_party_id` | Client Management | Relying party id for client-mgmt create |
| `iam_url` | Client Management (`Get Auth token`) | IAM (Keycloak) base URL; the request appends `/auth/realms/mosip/protocol/openid-connect/token` |
| `client_mgmt_token` | Client Management | Bearer JWT (only needed if scope enforcement is enabled; leave empty otherwise). Set by **Get Auth token** |
| `client_id`, `client_private_key`, `client_public_key` | All | Generated automatically by **Create client**; every request signs with these |
| `individual_id` | FAPI2.0 flow (`Flow execute — enter uin`), User Mgmt | MOSIP UIN; OTP and password branches only. Defaulted (random) by **User Mgmt → Mock → Create User** if empty |
| `otp` | FAPI2.0 flow (`Flow execute — enter OTP`) | OTP value; OTP branch only |
| `password` | FAPI2.0 flow (`Flow execute — enter password`), User Mgmt | No default in the environment file — set it manually, or let **User Mgmt → Mock → Create User** default it to `Mosip@123` |
| `mock_identity_system_url` | User Mgmt | esignet-mock-services base URL; only relevant when `MOSIP_ESIGNET_AUTHN_PROVIDER=mock` |
| `sunbird_url` | Sunbird Registry | Sunbird registry base URL |
| `sunbird_individual_id`, `sunbird_full_name`, `sunbird_dob` | Sunbird Registry, FAPI2.0 flow (Sunbird KBI branch) | Generated identity; set by **Create Policy (Identity)**, consumed by the KBI branch |
| `sunbird_insurance_id` | Sunbird Registry | `osid` of the created registry record; set by **Create Policy (Identity)** |
| `sunbird_cleanup` | Sunbird Registry | Set to `true` to enable **Delete Policy**; left unset so it is skipped by default |
| `code_verifier`, `code_challenge` | FAPI2.0 flow | PKCE, generated per-run |
| `request_uri` | FAPI2.0 flow | Set from the PAR response |
| `dpop_jkt`, `dpop_private_key`, `dpop_public_key` | FAPI2.0 flow | DPoP key, generated by Initiate PAR |
| `execution_id`, `auth_id`, `challenge_token`, `action_ref`, `assertion` | Flow execute steps | Set automatically as the flow progresses |
| `wallet_request_uri`, `wallet_state`, `wallet_binding`, `wallet_deep_link`, `wallet_nonce` | FAPI2.0 flow (linked-wallet branch) | Set by **Flow execute — select wallet** / **Wallet — get request object**. Clear `wallet_binding` to test the cross-device path |
| `wallet_vp_response` | FAPI2.0 flow (linked-wallet branch) | Encrypted wallet response from a test wallet; **Wallet — submit VP response** is skipped while empty |
| `wallet_response_code`, `wallet_user_code` | FAPI2.0 flow (linked-wallet branch) | Set by the wallet steps (or `wallet_response_code` pasted from a real wallet's redirect); each is cleared once used |
| `wallet_decline` | FAPI2.0 flow (linked-wallet branch) | Set to `true` to enable **Wallet — decline (negative)** |
| `code`, `access_token`, `id_token` | Auth callback / Exchange Code for Token | Set automatically as the flow progresses; `id_token` is not pre-declared in the environment file |

`client_assertion` and `par_client_assertion` are **collection variables**, not environment variables — see [the section above](#the-two-client-assertions-collection-variables).

## `private_key_jwt` at PAR and the token endpoint

Both **Initiate PAR** and **Exchange Code for Token** sign their own `private_key_jwt` in their pre-request script: PS256, `iss`/`sub` = `client_id`, `aud` = `par_audience`/`audience` respectively (falls back to the issuer: `{{baseUrl}}`), plus a DPoP proof reusing the key generated by Initiate PAR. The DPoP `htu` is always the matching endpoint URL (`{{baseUrl}}/oauth2/par` or `{{baseUrl}}/oauth2/token`) and is not controlled by the audience variables.

- `client_assertion_type`: `urn:ietf:params:oauth:client-assertion-type:jwt-bearer`
- All signing uses the Postman runtime (`crypto.subtle`) — no external script is needed during a run.

## Troubleshooting

| Symptom | Likely cause |
|---------|----------------|
| **Create client** fails with a `crypto.subtle` error | Update Postman (needs `crypto.subtle.generateKey` support), or set `client_private_key` + `client_public_key` + `client_id` manually |
| Token returns `invalid_client` | Run **Create client** again, or check that `client_id`/`client_private_key` weren't overwritten by a later Create client run |
| Token/PAR returns `invalid_client` after editing an audience | The `audience` / `par_audience` must equal the **issuer** (`{{baseUrl}}`), not the endpoint URL — set them to `{{baseUrl}}` or clear them to use the issuer fallback |
| DPoP proof rejected (`invalid_dpop_proof`) | The DPoP `htu` is always derived from `{{baseUrl}}` in each pre-request script — verify `baseUrl` matches the server you are targeting |
| Client Management returns 401 | `security_config.issuer_url`/`jwks_url` are set in `esignet-service/data/deployment.yaml` (enforcement on) — supply a valid `client_mgmt_token`, or clear those settings to disable enforcement |
| Discovery / health fails | Server not running, or `baseUrl` does not match `MOSIP_ESIGNET_HOST` |
| `Flow execute — enter uin`/`enter OTP` fails | `MOSIP_ESIGNET_AUTHN_PROVIDER` doesn't match how the identity was seeded (`mock` for **User Mgmt**-seeded identities, `mosip` for real MOSIP identities), or `individual_id`/`otp` not set |
| OTP/password branch fails with an unknown-identity error under `MOSIP_ESIGNET_AUTHN_PROVIDER=mock` | Run **User Mgmt → Mock → Create User** first to seed the identity, and check `mock_identity_system_url` is reachable |
| `Flow execute — enter password` blocks with a "Set otp…" error | Its pre-request guard checks `otp`, not `password` — set any non-empty `otp` value to satisfy it even though the password branch doesn't use it |
| FAPI2.0 flow fails at PAR or token | Server's Redis is older than 6.2, or the client wasn't created with `require_pushed_authorization_requests`/`dpop_bound_access_tokens` |
| `Flow execute — sunbird KBI` fails with a "Set sunbird_*" error | Run **Sunbird Registry → Create Policy (Identity)** first to seed `sunbird_individual_id`/`sunbird_full_name`/`sunbird_dob`, and make sure `authContextRefs` on the client includes `"mosip:idp:acr:knowledge"` |
| A `Flow execute` step returns an unexpected-input error | You ran a branch that doesn't match the ACR the server actually offered after **select acr** — check the response's `data.inputs` and run the matching branch only (see [FAPI2.0 flow](#fapi20-flow)) |
| **Flow execute — select wallet** returns `ERROR` `FET-1076` / `FET-1077` | The flow's `openid4vp_verify` node has no `presentation_definition_id` (1076), or the verifier configuration has no entry for it (1077) |
| **Wallet — get request object** returns 404 `EUDI-1002` | The request expired, or `wallet_request_uri` is from an earlier run — run **select wallet** again |
| **Flow execute — wallet poll** returns `ERROR` `FET-1078` | The OpenID4VP request expired before the wallet answered — start the flow again from **Initiate PAR** |
| **Flow execute — wallet poll** returns `ERROR` `FET-1079` after a valid presentation | The presentation was verified but the authn provider rejected the holder — check that `MOSIP_ESIGNET_AUTHN_PROVIDER` supports wallet (OpenID4VP) credentials |
| `Flow execute — enter uin` captcha rejected | The request sends a hardcoded placeholder (`test-captcha-token`); this only passes if the server's captcha validation is disabled/mocked for your environment |
