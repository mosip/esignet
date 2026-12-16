# ACR (Authentication Context Class Reference)

ACR values use a fixed namespace, `mosip:idp:acr:<method>`, rather than free-form values.

## 1. Registerable ACR values

A client's `authContextRefs` field must contain at least one value from the allow-list
(`esignet-service/internal/clientmgmt/validate.go`). Which allow-list applies depends on the API
path, not the profile: `ValidateCreate` (`POST /client-mgmt/client` and its deprecated
per-profile aliases) always uses the broader `allowedACRAll`. `ValidateUpdate`/`ValidatePatch` also
use `allowedACRAll`, **except** `PUT /client-mgmt/oidc-client/{client_id}` (the deprecated
OIDC-profile update alias), which is restricted to the narrower `allowedACROIDCPut`.

```go
var allowedACRAll = map[string]struct{}{
	"mosip:idp:acr:static-code":    {},
	"mosip:idp:acr:generated-code": {},
	"mosip:idp:acr:linked-wallet":  {},
	"mosip:idp:acr:biometrics":     {},
	"mosip:idp:acr:id-token":       {},
	"mosip:idp:acr:password":       {},
	"mosip:idp:acr:knowledge":      {},
}
```

Empty `authContextRefs` is rejected (`invalid_acr`). API field name: `authContextRefs`; stored as a
JSON string array in `client_detail.acr_values`.

`acr_values_supported` in the OpenID discovery document (see
[`well-known/openid-configuration.md`](well-known/openid-configuration.md)) is a separate,
narrower set — the fixed ACR→AMR map below, not this allow-list.

## 2. ACR → AMR mapping (fixed, not configurable)

Set unconditionally in `esignet-service/internal/config/app.go`'s `applyDefaults` — there is no
`deployment.yaml` key for this:

```go
cfg.OAuth.AuthClass.AcrAMR = map[string][]string{
	"mosip:idp:acr:generated-code": {},
	"mosip:idp:acr:biometrics":     {},
	"mosip:idp:acr:knowledge":      {},
	"mosip:idp:acr:password":       {},
	"mosip:idp:acr:linked-wallet":  {},
}
cfg.OAuth.AuthClass.Amrs = []string{}
```

`static-code` and `id-token` are registerable (§1) but absent from this map, so they are not advertised
in discovery and cannot be requested at `/authorize`.

## 3. ACR → login-screen mapping

`esignet-service/data/flows/flow-esignet.yaml`, `prompt_acr` node's `authMethodMapping`:

```yaml
properties:
  authMethodMapping:
    "mosip:idp:acr:generated-code": acr_otp
    "mosip:idp:acr:password": acr_password
    "mosip:idp:acr:biometrics": acr_bio
    "mosip:idp:acr:knowledge": acr_kbi
    "mosip:idp:acr:linked-wallet": acr_wallet
```

`acr_wallet` leads to the `openid4vp_verify` node (`OpenID4VPVerifyExecutor`), which runs an
OpenID4VP presentation and shows the QR code / deep link on the `prompt_wallet` view. Its
`presentation_definition_id` property is the verifier ID looked up through the
`VCVerifierClientConfigProvider` (`esignet-service/internal/engine/verifier_client_config_provider.go`),
which supplies the DCQL query, trusted issuers and response mode. The wallet endpoints this exposes
are `GET` and `POST /openid4vp/request` (both are always served; `request_uri_method` in the deep
link tells the wallet which to use; see `MOSIP_ESIGNET_OPENID4VP_REQUEST_URI_METHOD` in
[configuration §13](../configuration.md#13-openid4vp-linked-wallet-login)),
`POST /openid4vp/response` and `POST /openid4vp/response-code`; see `docs/esignet-openapi.yaml`.

No env var or `deployment.yaml` key controls this — it is edited directly in the flow YAML under
`<DATA_DIR>/flows/`.

> **Planned change (next release):** ACR validation will be driven by the list of ACRs defined in
> `config/app.go`, and the values currently hardcoded in `clientmgmt/validate.go` will be removed.
