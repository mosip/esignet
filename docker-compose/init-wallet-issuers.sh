#!/bin/bash
# CI ONLY. Runs once, before eSignet starts (wallet-issuers service in docker-compose-ci.yaml), to set up
# the credential issuers of the api-test wallet scenarios. Nothing here is committed or reused between
# stacks: the keys live in Docker volumes, which `docker compose down -v` deletes.
#
#   $KEYS_DIR/listed.pem, unlisted.pem  private key + certificate, for the simulated wallet (apitest)
#   $TRUSTED_DIR/<sha256>.pem           both certificates, eSignet's trusted issuer directory
#   esignet.verifier_client_config      the wallet row, trusting only the "listed" issuer
set -euo pipefail
: "${KEYS_DIR:?}" "${TRUSTED_DIR:?}"

VERIFIER_ID=esignet-linked-wallet # MOSIP_ESIGNET_OPENID4VP_VERIFIER_ID of the esignet service
ISSUER_URI=https://wallet-issuer.api-test.invalid

# Each issuer is kept if it already exists: eSignet reads the certificates at startup, so replacing them
# on a second `up` would leave a running eSignet trusting the old ones.
work=$(mktemp -d)
for name in listed unlisted; do
  [ ! -s "$KEYS_DIR/$name.pem" ] || continue
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$work/key.pem"
  openssl req -x509 -new -key "$work/key.pem" -sha256 -days 365 -out "$work/cert.pem" \
    -subj "/O=api-test/CN=eSignet CI wallet issuer ($name) - TEST ONLY" \
    -addext "subjectAltName=URI:$ISSUER_URI" \
    -addext "keyUsage=critical,digitalSignature,keyCertSign"
  thumbprint=$(openssl x509 -in "$work/cert.pem" -outform DER | sha256sum | cut -d' ' -f1)
  cp "$work/cert.pem" "$TRUSTED_DIR/$thumbprint.pem"
  cat "$work/key.pem" "$work/cert.pem" > "$KEYS_DIR/$name.pem"
done
listed=$(openssl x509 -in "$KEYS_DIR/listed.pem" -outform DER | sha256sum | cut -d' ' -f1)

# The database can report healthy while init-ci.sql is still running; it accepts TCP only after that.
for i in $(seq 1 60); do
  psql -qtA -c 'SELECT 1 FROM esignet.verifier_client_config LIMIT 1' > /dev/null 2>&1 && break
  [ "$i" -lt 60 ] || { echo "database not ready" >&2; exit 1; }
  sleep 1
done

# additional_config is NULL, so trusted-issuer enforcement is on (the default).
psql -v ON_ERROR_STOP=1 -v id="$VERIFIER_ID" -v issuers="[\"$listed\"]" <<'SQL'
INSERT INTO esignet.verifier_client_config (id, wallet_uri, client_id_scheme, client_id, response_mode,
	credential_format, credential_type, individual_id_claim, trusted_issuers, claim_mappings,
	additional_config, is_active, cr_dtimes) VALUES
(:'id', 'openid4vp://', 'x509_hash', NULL, 'direct_post.jwt', 'dc+sd-jwt',
	'https://mosip.io/vct/NationalIDCredential', 'uin', :'issuers', NULL, NULL, TRUE, now())
ON CONFLICT (id) DO UPDATE SET trusted_issuers = EXCLUDED.trusted_issuers;
SQL
echo "wallet row $VERIFIER_ID trusts issuer $listed"
