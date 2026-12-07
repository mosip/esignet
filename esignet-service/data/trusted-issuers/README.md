# Trusted issuers

Issuer CA certificates trusted for linked-wallet (OpenID4VP) login. Each entry of
`verifier_client_config.trusted_issuers` is the thumbprint of one file here. Configure the
directory with `openid4vp.trusted_issuers.dir` in `deployment.yaml` or `MOSIP_ESIGNET_TRUSTED_ISSUERS_DIR`
(default `<DATA_DIR>/trusted-issuers`); in Kubernetes, mount a ConfigMap or Secret over it.

- One PEM `CERTIFICATE` per file, named `<thumbprint>.pem`.
- Thumbprint = lowercase hex SHA-256 of the certificate's DER encoding.
- The certificate must be a CA (`basicConstraints CA:TRUE`).
- Files without the `.pem` extension (like this README) are ignored.

No CA is shipped: `*.pem` is git-ignored, and each environment provides its credential issuer's CA.

## Testing trusted-issuer checks on a dev machine

Create a throwaway CA, drop it here, and point the verifier client config at it (insert the row
first; see the [local setup guide](../../../docker-compose/README.md#linked-wallet-openid4vp-login)):

```bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
  -keyout dev-ca.key -out dev-ca.pem -subj "/CN=Dev VC Issuer CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -addext "subjectKeyIdentifier=hash"

TP=$(openssl x509 -in dev-ca.pem -outform DER | sha256sum | cut -d' ' -f1)
cp dev-ca.pem "$TP.pem"
```

```sql
UPDATE verifier_client_config
   SET trusted_issuers = '["<TP>"]', additional_config = '{"enforce_trusted_issuer":true}'
 WHERE id = 'esignet-linked-wallet';
```

Restart eSignet (the directory is read at startup) and issue test credentials whose `x5c` chain
ends at `dev-ca.pem`, signed with `dev-ca.key`. Keep `dev-ca.key` out of this directory and out of
git.

See [`docs/configuration.md`](../../../docs/configuration.md) §13.
