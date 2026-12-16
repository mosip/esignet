# eSignet-go local setup guide

Step-by-step guide for running eSignet locally via Docker Compose.

---

## Table of Contents

1. [Overview](#overview)
2. [Prerequisites](#prerequisites)
3. [Understanding the Compose Files](#understanding-the-compose-files)
4. [Option A — Containerized Deployment](#option-a--containerized-deployment)
   - [Start services](#1-start-services)
   - [Verify services are healthy](#2-verify-services-are-healthy)
   - [Verify database initialization](#3-verify-database-initialization)
5. [Option B — Developer Mode (run from source)](#option-b--developer-mode-run-from-source)
6. [Running eSignet on MySQL](#running-esignet-on-mysql)
7. [Running the OIDC Happy Flow](#running-the-oidc-happy-flow)
8. [Linked-wallet (OpenID4VP) login](#linked-wallet-openid4vp-login)
9. [Mock Relying Party (External)](#mock-relying-party-external)
10. [Troubleshooting](#troubleshooting)
11. [Tearing Down / Resetting](#tearing-down--resetting)
12. [Further Reading](#further-reading)

---

## Overview

This guide runs eSignet using the compose files in this directory. Choose PostgreSQL or MySQL for eSignet's database. The PostgreSQL configuration runs four services — PostgreSQL, a Mock Identity System, the eSignet OIDC service, and the OIDC login UI. Choosing MySQL adds a MySQL service for eSignet while the Mock Identity System continues to use PostgreSQL.

These Compose configurations include local/test credentials, a software keystore and a mock identity backend. They are not a hardened production configuration; production deployment requires appropriate credentials, key management and an identity backend.

---

## Prerequisites

| Requirement | Notes |
|---|---|
| Docker Engine + Compose plugin | [Install Docker](https://docs.docker.com/engine/install/); verify with `docker compose version` |
| Free RAM | 4 GB minimum, 8 GB recommended |
| Free disk | ~2 GB for pulled images |
| Free ports | **5455**, **8082**, **8088**, **3000** — must not be in use before starting (**3307** as well if you choose MySQL) |
| `curl` | For health checks from the terminal (optional) |
| Browser | For the OIDC UI flow |

---

## Understanding the Compose Files

There are two compose files in this directory. Choose the one that matches your goal. The stack that CI runs the automated tests against is separate; see [`ci/README.md`](ci/README.md).

### `docker-compose.yaml` — Containerized Deployment

Brings up the full stack: the database, the Mock Identity System, eSignet and the UI. eSignet runs on **PostgreSQL or MySQL, selected with a Compose profile**: `postgres` or `mysql`. Enable only one profile at a time; eSignet and the UI do not start without one.

| Service | Profile | Image | Host Port | Role |
|---|---|---|---|---|
| `database` | always | `postgres:bookworm` | **5455** | PostgreSQL — two databases: `mosip_esignet` and `mosip_mockidentitysystem`, schemas and seed data created automatically via `init.sql`. The Mock Identity System always uses it, even when eSignet runs on MySQL |
| `database-mysql` | `mysql` | `mysql:8.4` | **3307** | MySQL — `mosip_esignet` database and `esignetuser` created through [`init-mysql.sh`](init-mysql.sh) |
| `mock-identity-system` | always | `mosipid/mock-identity-system:**` | **8082** | Mock identity backend — simulates a national ID system; supports OTP, PIN, and password auth |
| `esignet-postgres` | `postgres` | `mosipid/esignet:**` | **8088** | eSignet OIDC/OAuth2 service on PostgreSQL |
| `esignet-mysql` | `mysql` | `mosipid/esignet:**` | **8088** | eSignet OIDC/OAuth2 service on MySQL |
| `esignet-ui` | `postgres`, `mysql` | `mosipid/oidc-ui:**` | **3000** | OIDC login UI — nginx-served React app; proxies API calls to whichever eSignet service is running |

The two eSignet services differ only in their database settings. Both answer to the network name `esignet`, so the UI's nginx proxy (`esignet:8088`) works with either.

Startup order enforced by `depends_on`:
- PostgreSQL: `database` (healthy) → `mock-identity-system` → `esignet-postgres` → `esignet-ui`
- MySQL: `database` (healthy) → `mock-identity-system`, and `database-mysql` (healthy) → `esignet-mysql` → `esignet-ui`

`esignet-ui` depends on both eSignet services with `required: false`, so it waits only for the one in the selected profile. This needs Docker Compose v2.20.2 or later.

### `dependent-docker-compose.yaml` — Dev Dependencies Only

Brings up **only the infrastructure services** (PostgreSQL + Mock Identity System). Use this when you are running `esignet-service` from source and don't want the containerised eSignet or UI.

| Service | Image | Host Port | Role |
|---|---|---|---|
| `database` | `postgres:bookworm` | **5455** | PostgreSQL (same init.sql as above) |
| `mock-identity-system` | `mosipid/mock-identity-system:**` | **8082** | Mock identity backend |

---

## Option A — Containerized Deployment

All commands are run from this directory (`docker-compose/`).

### 1. Start services

```bash
docker compose --profile postgres up -d
```

Docker pulls the images (first run takes a few minutes) and starts all four services in dependency order. The PostgreSQL container runs `init.sql` on its first start, creating both databases, schemas, tables, and seed data automatically. To run on MySQL instead, see [Running eSignet on MySQL](#running-esignet-on-mysql).

Watch startup progress:

```bash
docker compose --profile postgres logs -f
```

Press `Ctrl+C` to stop following logs; the services keep running.

### 2. Verify services are healthy

```bash
docker compose --profile postgres ps
```

Expected output — all four services should be `running` (the `database` service will show `healthy` once its healthcheck passes):

```
NAME                                          SERVICE                STATUS
docker-compose-database-1                     database               running (healthy)
docker-compose-mock-identity-system-1         mock-identity-system   running
docker-compose-esignet-postgres-1             esignet-postgres       running
docker-compose-esignet-ui-1                   esignet-ui             running
```

Verify each service responds:

```bash
# eSignet service health
curl http://localhost:8088/health
# Expected: {"status":"UP"} or similar

# OIDC discovery endpoint (via the UI nginx proxy)
curl http://localhost:3000/.well-known/openid-configuration
# Expected: JSON with issuer, authorization_endpoint, token_endpoint, etc.

# JWKS endpoint
curl http://localhost:3000/.well-known/jwks.json
# Expected: JSON with "keys" array

# Mock Identity System
curl http://localhost:8082/v1/mock-identity-system/actuator/health
# Expected: {"status":"UP"}

# OIDC UI (browser)
# Open http://localhost:3000 — should show eSignet details page
```

If `esignet` takes longer to start (it waits for `mock-identity-system`), wait 30–60 seconds and retry.

### 3. Verify database initialization (optional)

Confirm both databases and schemas were created by `init.sql`:

```bash
docker compose exec database psql -U postgres -c "\l"
```

Expected output includes:

```
   Name                   | Owner
--------------------------+----------
 mosip_esignet            | postgres
 mosip_mockidentitysystem | postgres
```

Verify the eSignet schema:

```bash
docker compose exec database psql -U postgres -d mosip_esignet -c "\dt esignet.*"
```

Expected tables: `ca_cert_store`, `client_detail`, `consent_detail`, `consent_history`, `key_alias`, `key_policy_def`, `key_store`, `public_key_registry`

Verify the mock identity schema:

```bash
docker compose exec database psql -U postgres -d mosip_mockidentitysystem -c "\dt mockidentitysystem.*"
```

Expected tables: `ca_cert_store`, `key_alias`, `key_policy_def`, `key_store`, `kyc_auth`, `mock_identity`, `partner_data`, `verified_claim`

---

## Option B — Developer Mode (run from source)

Use `dependent-docker-compose.yaml` to start only PostgreSQL and the Mock Identity System, then run the eSignet service from source.

> **Windows (CMD/PowerShell):** use Git Bash or WSL for the `cp` and `./make.sh` commands below — they are shell scripts and do not run natively in CMD or PowerShell. The `docker compose` commands work in any terminal.

```bash
# 1. Start infrastructure only (all platforms)
docker compose -f dependent-docker-compose.yaml up -d

# 2. Configure the service
cd ../esignet-service

# Linux / macOS / Git Bash
cp .env.example .env

# Windows CMD (if not using Git Bash)
copy .env.example .env

# The .env.example defaults do not match the dependent compose — update these lines:
#   DATABASE_PORT=5455          (compose maps postgres to host port 5455, not 5432)
#   DATABASE_USERNAME=postgres  (compose user is postgres, not esignet)
#   DB_DBUSER_PASSWORD=postgres
#   KEYMANAGER_PKCS12_FILE_PATH=./keystore.pfx  (keymanager auto-provisions this file on first startup; /opt/mosip/test.pfx does not exist locally)

# 3. Run the service (Linux / macOS / Git Bash) — keymanager provisions its own keys on first start
./make.sh run    # starts the service on port 8088
```

See [`esignet-service/README.md`](../esignet-service/README.md) for the full environment-variable reference and build options.

For the UI, run separately:

```bash
# all platforms
cd ../oidc-ui
npm install
npm run dev   # starts on port 3000 (Vite dev server)
```

---

## Running eSignet on MySQL

eSignet supports both PostgreSQL and MySQL 8.4; choose the database that fits your deployment. The sections above run on PostgreSQL. To run on MySQL instead, use the `database-mysql` service, which sits behind the `mysql` Compose profile. Like the PostgreSQL `database` service, it has no named data volume: each new container starts empty and runs the canonical scripts in [`db_scripts/mysql/mosip_esignet`](../db_scripts/mysql/mosip_esignet) through [`init-mysql.sh`](init-mysql.sh), creating the `mosip_esignet` database, the `esignetuser` application user, all tables and the seed data. The Mock Identity System keeps using PostgreSQL.

Default credentials are for local use only; override them with `ESIGNET_MYSQL_ROOT_PASSWORD` and `ESIGNET_MYSQL_PASSWORD` before `up` (they are applied when the container initializes its database).

> Selecting the `mysql` profile starts `database-mysql`, `esignet-mysql` and `esignet-ui`. No extra Compose file is needed. The Mock Identity System and its PostgreSQL `database` start in both modes.

### Containerized deployment on MySQL

```bash
docker compose --profile mysql up -d
```

Enable only one of `postgres` and `mysql`; both use host ports 3000 and 8088. To switch databases, stop the running stack first:

```bash
docker compose --profile postgres down
docker compose --profile mysql up -d
```

As with PostgreSQL, `down` removes the containers, so the next `up` starts with a fresh MySQL database and a fresh keystore:

```bash
docker compose --profile mysql down
```

### Developer mode on MySQL

```bash
docker compose -p esignet-mysql-dev -f dependent-docker-compose.yaml --profile mysql up -d
```

MySQL is published on host port **3307**. Then, in `esignet-service/.env` (or the environment), set:

```
DB_DRIVER=mysql
DATABASE_HOST=localhost
DATABASE_PORT=3307
DATABASE_NAME=mosip_esignet
DATABASE_USERNAME=esignetuser
DATABASE_PASSWORD=localtest
KEYMANAGER_DB_SCHEMA=mosip_esignet
KEYMANAGER_PKCS12_FILE_PATH=./keystore.pfx
```

`KEYMANAGER_DB_SCHEMA` must equal the MySQL database name. If `DATABASE_URL` is set it takes precedence over these values, so unset it. The same `keystore.pfx` can serve both databases, because each database only references the key aliases it created. Do not delete it while either database still holds key aliases, or eSignet fails to start with `alias not found`; if you delete it, also reset the databases that use it.

---

## Running the OIDC Happy Flow

The `init.sql` seed data includes one pre-registered mock identity you can use immediately:

| Field | Value |
|---|---|
| Individual ID | `1774231323` |
| PIN | `545411` |
| OTP | `111111` (the mock OTP channel always accepts this static value) |
| Email | `siddhartha.km@gmail.com` |
| Phone | `+919427357934` |

The hCaptcha key configured in compose (`10000000-ffff-ffff-ffff-000000000001`) is the official hCaptcha test key — it always passes without solving a real CAPTCHA.

### End-to-end flow using the Postman collection

The easiest way to walk through the full OIDC flow is via the included Postman collection:

1. Import both files from [`postman-collection/`](../postman-collection/) into Postman.
2. The collection includes requests for:
   - Registering an OIDC client (`POST /client-mgmt/oidc-client`)
   - Initiating an authorization request (`GET /authorize`)
   - Completing authentication (OTP or PIN via the Mock ID system)
   - Exchanging the authorization code for tokens (`POST /oauth2/token`)
   - Fetching user claims (`GET /oidc/userinfo`)
3. Use the pre-seeded individual ID `1774231323` and PIN `545411` when prompted.

### Manual flow overview

```
1. Register an OIDC client
   POST http://localhost:8088/client-mgmt/client
   (see Postman collection for the request body)

2. Initiate authorization (browser)
   http://localhost:8088/oauth2/authorize?client_id={CLIENT_ID}&redirect_uri={REDIRECT_URI}&prompt=consent&response_type=code&scope=openid%20email%20profile&claims={CLAIMS}&state={STATE}&code_challenge={CODE_CHALLENGE}&code_challenge_method=S256
   The OIDC UI login screen appears.

3. Authenticate
   Enter Individual ID: 1774231323
   Enter PIN: 545411
   Solve CAPTCHA: any input works (test key)

4. Approve consent
   Review the requested claims and click Allow.

5. Receive authorization code
   Redirected to your redirect_uri with ?code=<auth_code>

6. Exchange code for tokens
   POST http://localhost:8088/oauth2/token
   grant_type=authorization_code&code=<auth_code>&...

7. Fetch user info
   GET http://localhost:8088/oidc/userinfo
   Authorization: Bearer <access_token>
```

---

## Linked-wallet (OpenID4VP) login

Login with a wallet (`mosip:idp:acr:linked-wallet`) needs a row in the `verifier_client_config` table
describing the wallet. The local databases seed none, so a wallet login fails with `FET-1077` until
you add one. Save one of the statements below as `wallet-row.sql`; the `id` must match the flow
node's `presentation_definition_id` (`esignet-linked-wallet`). The columns are described in the
[table DDL](../db_scripts/postgresql/mosip_esignet/ddl/esignet-verifier_client_config.sql); the
provider settings are in
[configuration guide section 13](../docs/configuration.md#13-openid4vp-linked-wallet-login).
This release accepts only the `dc+sd-jwt` credential format.

The wallet button label comes from the flow and i18n files, not from this table. The existing
generic wallet option can open any wallet that supports the standard `openid4vp://` URI. A wallet
that needs a custom URI should have its own verifier row and its own flow option pointing to that
row's `id`.

**With a real credential issuer.** Put the issuer's CA certificate in the trusted issuers directory as
`<thumbprint>.pem` (see [`trusted-issuers/README.md`](../esignet-service/data/trusted-issuers/README.md))
and list its thumbprint:

```sql
INSERT INTO verifier_client_config (id, wallet_uri, client_id_scheme, client_id,
  response_mode, credential_format, credential_type, individual_id_claim, trusted_issuers,
  claim_mappings, additional_config, is_active, cr_dtimes) VALUES
('esignet-linked-wallet', 'openid4vp://', 'pre-registered', 'esignet-verifier',
  'direct_post.jwt', 'dc+sd-jwt', '<issuer vct>', 'uin',
  '["<sha256 thumbprint of the issuer CA>"]', NULL, NULL, TRUE, NOW());
```

**Local testing with the api-test wallet simulator.** By default the simulator signs with a fresh
self-signed issuer on every run, so this row turns the trusted-issuer check off and accepts any issuer.
Use it on a local machine only, never in a real deployment. (The CI stack
tests with the check on, using issuers generated by [`ci/init-wallet-issuers.sh`](ci/init-wallet-issuers.sh).)

```sql
INSERT INTO verifier_client_config (id, wallet_uri, client_id_scheme, client_id,
  response_mode, credential_format, credential_type, individual_id_claim, trusted_issuers,
  claim_mappings, additional_config, is_active, cr_dtimes) VALUES
('esignet-linked-wallet', 'openid4vp://', 'x509_hash', NULL,
  'direct_post.jwt', 'dc+sd-jwt',
  'https://mosip.io/vct/NationalIDCredential', 'uin', '[]', NULL,
  '{"enforce_trusted_issuer":false}', TRUE, NOW());
```

Load it into the running database; eSignet picks up a new row without a restart:

```bash
# PostgreSQL
docker compose exec -T -e PGOPTIONS=--search_path=esignet database psql -U postgres -d mosip_esignet < wallet-row.sql
# MySQL
docker compose exec -T database-mysql mysql -uesignetuser -plocaltest mosip_esignet < wallet-row.sql
```

In developer mode, add the same `-f dependent-docker-compose.yaml` (and `-p`) options you used to
start the stack.

New rows are available immediately because missing rows are not cached. Changes to an existing row,
including setting `is_active` to `FALSE`, can take up to
`openid4vp.verifier_client_config_cache_ttl_secs` seconds to appear. Restarting eSignet also clears
its in-process state.

---

## Mock Relying Party (External)

An end-to-end OIDC flow also involves a relying party. The Mock Relying Party is a test web application that acts as the OIDC client, initiates the authorization flow, and receives tokens. Its compose setup lives in a separate MOSIP repository:

[mosip/esignet-mock-services — docker-compose setup](https://github.com/mosip/esignet-mock-services/blob/develop/docker-compose/mock-relying-party-README.md)

TODO: update the link above to point to the master branch before release

Follow that guide to bring up the Mock Relying Party Portal alongside this stack. Until then, use the Postman collection above to exercise the full flow.

---

## Troubleshooting

**Port already in use**

```bash
# Linux/macOS
lsof -i :8088
# Windows
netstat -ano | findstr :8088
```

Stop the conflicting process or change the host port in `docker-compose.yaml` (left side of `ports: - HOST:CONTAINER`).

**`database` never becomes healthy**

The healthcheck runs `pg_isready -U postgres` every 5 seconds, up to 20 retries (100 seconds total). If it still fails:

```bash
docker compose --profile postgres logs database
```

Look for permission errors or disk-full messages.

**`mock-identity-system` fails to start**

It depends on the database being healthy. Common causes:
- The `init.sql` script failed (check `docker compose --profile postgres logs database` for SQL errors).
- Insufficient memory — the Spring Boot container needs at least 512 MB.

```bash
docker compose --profile postgres logs mock-identity-system
```

**`esignet-postgres` / `esignet-mysql` exits immediately**

```bash
docker compose --profile postgres logs esignet-postgres   # or: --profile mysql logs esignet-mysql
```

Common causes:
- Database not ready yet — re-run `docker compose --profile postgres up -d` (or `--profile mysql`) after the database is healthy.
- PKCS12 keystore not found — the container uses a bundled test keystore; if you've mounted a custom one, verify the path and password.

**Images not found / pull errors**

```bash
docker pull mosipid/esignet:**
docker pull mosipid/oidc-ui:**
```

Note: Can use "latest" tag or released version tag.

Check your internet connection or Docker Hub rate limits.

**OIDC discovery returns a connection error from the UI**

The `esignet-ui` nginx proxies `/v1/esignet/` to `esignet:8088` using the internal Docker network (both eSignet services answer to the name `esignet`). If the proxy fails, eSignet may not have started yet. Wait 30 seconds and refresh.

**CAPTCHA blocks login**

The compose file uses hCaptcha test key `10000000-ffff-ffff-ffff-000000000001`, which always passes. If you see a real CAPTCHA challenge, the key has been changed — check `MOSIP_ESIGNET_CAPTCHA_SITE_KEY` in `docker-compose.yaml`.

---

## Tearing Down / Resetting

Run all commands from the `docker-compose/` directory.

### Containerized deployment (docker-compose.yaml)

Stop all services and keep the database volume (data is preserved across restarts). Pass the same profile you started with, otherwise Compose does not stop that profile's services:

```bash
docker compose --profile postgres down      # or: --profile mysql
```

Stop all services and **delete all data** (full clean reset — `init.sql` will re-run on the next `up`):

```bash
docker compose --profile postgres down -v   # or: --profile mysql
```

Remove pulled images as well (frees disk space):

```bash
docker compose --profile postgres down -v --rmi all   # or: --profile mysql
```

### Developer mode (dependent-docker-compose.yaml)

```bash
docker compose -f dependent-docker-compose.yaml down
docker compose -f dependent-docker-compose.yaml down -v
docker compose -f dependent-docker-compose.yaml down -v --rmi all
```

---

## Further Reading

| Resource | Location |
|---|---|
| eSignet end-user guide (login flow walkthrough) | [docs.esignet.io/test/end-user-guide](https://docs.esignet.io/test/end-user-guide) |
| Relying party integration (authorize URL, client onboarding) | [docs.esignet.io/integration/relying-party](https://docs.esignet.io/integration/relying-party) |
| Mock Relying Party compose setup | [mosip/esignet-mock-services](https://github.com/mosip/esignet-mock-services/blob/release-0.14.x/docker-compose/README.md) |
| Architecture overview (backend + frontend components, flow engine, data model) | [`docs/architecture.md`](../docs/architecture.md) |
| OpenAPI spec (all REST endpoints with request/response schemas) | [`docs/esignet-openapi.yaml`](../docs/esignet-openapi.yaml) |
| Resource servers and OAuth permission scopes | [`docs/resource-servers-and-permissions.md`](../docs/resource-servers-and-permissions.md) |
| eSignet service — env vars, build, run from source | [`esignet-service/README.md`](../esignet-service/README.md) |
| OIDC UI — build, theming, runtime config | [`oidc-ui/README.md`](../oidc-ui/README.md) |
| Postman collection for API exploration | [`postman-collection/`](../postman-collection/) |
| Kubernetes / production deployment | [`deploy/README.md`](../deploy/README.md) |
| Helm charts | [`helm/`](../helm/) |
| API test harness (conformance suite + godog) | [`api-test/README.md`](../api-test/README.md) |
| Database schema scripts | [`db_scripts/`](../db_scripts/) |
