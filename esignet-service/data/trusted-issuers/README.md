# Trusted issuer CA certificates

This directory holds the public CA certificates trusted for linked-wallet (OpenID4VP) login.
Configure its path with `openid4vp.trusted_issuers.dir` in `deployment.yaml` or
`MOSIP_ESIGNET_TRUSTED_ISSUERS_DIR`. The default is `<DATA_DIR>/trusted-issuers`.

## File rules

- Each runtime `.pem` file must contain exactly one PEM `CERTIFICATE`. Certificate bundles and
  other trailing content are rejected.
- The certificate must be a CA certificate (`basicConstraints CA:TRUE`). It may be a root CA or an
  intermediate CA chosen as the trust anchor.
- The file name must be the lowercase hexadecimal SHA-256 hash of the certificate's DER bytes:
  `<thumbprint>.pem`.
- Files that do not end in `.pem`, including this README and the sample `.pem.example` file, are
  ignored.
- `verifier_client_config.trusted_issuers` is a JSON array of these file-name thumbprints, for
  example `["55c2...aa0e2"]`.

The file-name thumbprint and certificate key identifiers have different jobs:

- The SHA-256 thumbprint identifies the mounted file and is stored in `trusted_issuers`.
- eSignet reads the CA certificate's Subject Key Identifier (SKI) and sends its base64url value as
  the DCQL `aki` trusted-authority value.
- The credential issuer supplies the SD-JWT `x5c` chain. It must start with the signing certificate
  and include any intermediate certificates needed to reach the mounted CA.

Only public certificates belong here. Never mount or commit a CA private key or credential-signing
private key.

## Using the sample certificate

`sample-trusted-issuer.pem.example` is a public, self-signed CA certificate for file-format and
local setup checks. It has no matching private key in this repository and cannot issue test
credentials.

Calculate its thumbprint and copy it to a runtime file:

```bash
cd esignet-service/data/trusted-issuers
TP=$(openssl x509 -in sample-trusted-issuer.pem.example -outform DER | sha256sum | cut -d' ' -f1)
cp sample-trusted-issuer.pem.example "$TP.pem"
```

The sample certificate's expected thumbprint is
`55c2b4afd604590c30d9c6c30590990a79ea37adc4c65d8d14ea31ef632aa0e2`.

For a real issuer, repeat the hash-and-copy steps with that issuer's public root or intermediate CA
certificate. Mount the resulting `.pem` files with a Kubernetes ConfigMap or Secret, or place them
in the configured directory on a local machine.

See the [linked-wallet local setup guide](../../../docker-compose/README.md#linked-wallet-openid4vp-login)
for row examples and the [configuration guide](../../../docs/configuration.md#13-openid4vp-linked-wallet-login)
for provider settings and cache times.
