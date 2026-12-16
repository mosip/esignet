# API & UI test automation on pull requests

How the `run-apitest-pr`, `run-apitest-mysql-pr`, `run-conformance-pr` and `run-uitest-pr` CI jobs bring up
eSignet with Docker Compose and run the API, conformance and UI test suites against it, and how the "ChromeDriver not available" failure in the UI tests was fixed.

Issue: **#2618**

---

## Table of Contents

1. [What runs in CI](#what-runs-in-ci)
2. [Files involved](#files-involved)
3. [The ChromeDriver issue](#the-chromedriver-issue)
4. [Other changes needed for the UI tests](#other-changes-needed-for-the-ui-tests)
5. [Test reports](#test-reports)
6. [Running it locally](#running-it-locally)
7. [Troubleshooting](#troubleshooting)

---

## What runs in CI

Four jobs in [`.github/workflows/push-trigger.yml`](../../.github/workflows/push-trigger.yml) run on every
push and pull request, on `ubuntu-latest`. Each has its own runner and starts its own stack from
[`docker-compose.yaml`](docker-compose.yaml), so they run in parallel and share no state:

| Job | Runs | Extra services | When tests fail |
|---|---|---|---|
| `run-apitest-pr` | `api-test` surfaces `api`, `e2e` | — | Job fails |
| `run-apitest-mysql-pr` | The same, with eSignet on MySQL | MySQL | Job fails |
| `run-conformance-pr` | `api-test` surface `conformance` | Conformance suite | Warning only, job passes |
| `run-uitest-pr` | `ui-test` | Mock relying party service and UI | Job fails |

All four start Postgres, the mock identity system, esignet and esignet-ui, then:

1. **Start the stack** and wait until every service is healthy. A new runner starts with an empty
   database (see [Clean volumes on every run](#clean-volumes-on-every-run)).
2. **Run the tests**, then copy and upload the report.
3. **Print logs** and shut the stack down, removing its volumes.

`run-uitest-pr` first builds the ui-test jar with `mvn package` in `ui-test/` (the ui-test image copies
it from `target/`), using the Maven cache it shares with `build-uitest-esignet-local`.

`run-apitest-mysql-pr` adds [`docker-compose.mysql.yaml`](docker-compose.mysql.yaml) to the stack. It
points eSignet at MySQL 8.4, with the schema from `db_scripts/mysql/mosip_esignet` and the same test
clients as PostgreSQL, read from `init.sql`. The mock identity system stays on PostgreSQL. The
other jobs test eSignet on PostgreSQL only.

`run-conformance-pr` also waits for the suite's `/api/runner/available` to return 200. The suite's four
clients (`conformance-oidcc-client-1/2`, `conformance-fapi2-client-1/2`) are already seeded into
the database by [`init.sql`](init.sql); their private keys are in
[`conformance-suite-private/`](conformance-suite-private) (CI-only throwaway keys), mounted into `apitest`.

What makes each suite exit non-zero:

- **API and conformance:** any failed or errored case, or a surface that did not run to completion.
- **UI:** any failed scenario, or a run in which no scenario was executed. Skipped scenarios do not
  count, and neither do failures in the client/identity setup suites (logged as a warning): the stack
  has no Keycloak, so client creation cannot succeed here and the scenarios that need it are skipped.

Every job, including `run-conformance-pr`, also fails if its stack does not start.

Known issues do not fail either suite. List them in `known_issues` in the API config
(`api-test/data/config/config.mock.json`) or in `ui-test/src/main/resources/config/Known_Issues.txt`.

### Services

| Service | Image | Host port | Notes |
|---|---|---|---|
| `database` | `postgres:16-bookworm` | 5455 (host) | Seeded by `init.sql` |
| `mock-identity-system` | `mosipqa/mock-identity-system:0.14.x` | 8082 | |
| `wallet-issuers` | `postgres:16-bookworm` | — | One-shot, before `esignet`: creates the wallet scenarios' credential issuers |
| `esignet` | built from `esignet-service/` | 8080 | `MOSIP_ESIGNET_AUTHN_PROVIDER=mock` |
| `esignet-ui` | built from `oidc-ui/` | 3000 | nginx config: `nginx.conf` |
| `mock-relying-party-service` | `mosipqa/mock-relying-party-service:0.14.x` | 8888 | |
| `mock-relying-party-ui` | `mosipqa/mock-relying-party-ui:0.14.x` | 5000 | nginx config: `nginx-mock-rp.conf` |
| `conformance-mongodb`, `conformance-server`, `conformance-httpd` | OpenID Conformance Suite (`SUITE_IMAGE_TAG`, default `release-v5.1.42`) | 8443 (httpd) | Bridge network; mirrors `api-test/docker-compose.yml` |
| `conformance-esignet-proxy` | `alpine/socat` | — | Shares `conformance-server`'s network namespace and forwards its `localhost:3000` to the runner host, so the suite can reach eSignet at its real issuer URL |
| `apitest` | built from `api-test/` | — | One-shot test run: `conformance`, `api` and `e2e` surfaces (override with `APITEST_SURFACES`) |
| `ui-test` | built from `ui-test/` | — | One-shot test run, host network |

Startup order is enforced with `depends_on: condition: service_healthy`, so each service waits for
its dependencies' health checks.

---

## Files involved

| File | Purpose |
|---|---|
| [`.github/workflows/push-trigger.yml`](../../.github/workflows/push-trigger.yml) | The four test jobs |
| [`.github/actions/publish-test-report`](../../.github/actions/publish-test-report/action.yml) | Copies, lists, zips and uploads a suite's report |
| [`docker-compose/ci/docker-compose.yaml`](docker-compose.yaml) | The CI stack and both test runners |
| [`docker-compose/ci/docker-compose.mysql.yaml`](docker-compose.mysql.yaml) | Override that runs eSignet on MySQL |
| [`docker-compose/ci/init-mysql-clients.sh`](init-mysql-clients.sh) | Registers the test clients of `init.sql` in MySQL |
| [`docker-compose/ci/conformance-suite-private/`](conformance-suite-private) | Suite plan configs (`esignet-config.json`, `esignet-fapi2-config.json`): client ids and PRIVATE JWKS for the four seeded conformance clients. Synthetic CI-only keys; the public halves are in `init.sql` |
| [`docker-compose/ci/init-wallet-issuers.sh`](init-wallet-issuers.sh) | Run by `wallet-issuers`: generates two throwaway credential issuers for the wallet e2e scenarios and inserts the wallet row that trusts one of them. The keys exist only in Docker volumes |
| [`docker-compose/ci/init.sql`](init.sql) | Creates `mosip_esignet` and `mosip_mockidentitysystem`, key policies, the `esignet-mock-client` OIDC client and a mock identity (synthetic CI data) |
| [`docker-compose/ci/nginx.conf`](nginx.conf) | esignet-ui on port 3000; proxies `/v1/esignet/` and `/.well-known/*` to `localhost:8080` |
| [`docker-compose/ci/nginx-mock-rp.conf`](nginx-mock-rp.conf) | Mock RP UI on port 5000; proxies `/mock-relying-party-service/` to `localhost:8888` |
| [`ui-test/Dockerfile`](../../ui-test/Dockerfile) | Switched from Google Chrome to Debian Chromium (see below) |
| [`ui-test/entrypoint.sh`](../../ui-test/entrypoint.sh) | Unsets `DISPLAY` before starting the tests |

---

## The ChromeDriver issue

### Symptom

The `ui-test` container started, but every scenario failed because no browser session could be
created. ChromeDriver reported:

```
invalid session id: session deleted as the browser has closed the connection
from disconnected: Unable to receive message from renderer
```

Running Chrome directly inside the container showed the real cause:

```
qemu: uncaught target signal 6 (Aborted) - core dumped
```

### Root cause

The old `ui-test/Dockerfile` always downloaded the **amd64** builds of Google Chrome and
ChromeDriver. Google publishes no Linux arm64 build of Chrome or Chrome for Testing.

On an **arm64** Docker host (Apple Silicon, Windows on ARM, `ubuntu-24.04-arm` runners) the image is
therefore built as `linux/amd64` and runs under QEMU emulation. Chrome's renderer process crashes
under emulation, so ChromeDriver loses the browser as soon as a session starts. The Chrome and
ChromeDriver versions matched; version mismatch was not the problem.

A second, separate cause of the same error message was `ENV DISPLAY=:99` in the Dockerfile. There is
no X server at `:99` in the container, so headless Chrome's GPU process crash-loops when `DISPLAY` is
set.

### Fix

[`ui-test/Dockerfile`](../../ui-test/Dockerfile) now:

- uses **`debian:trixie-slim`** as the base and copies the Java 21 runtime in from
  `eclipse-temurin:21-jre`. Debian rather than Ubuntu because Ubuntu ships Chromium only as a
  snap, which does not run in Docker;
- installs **`chromium`** and **`chromium-driver`** from Debian. Debian builds both for amd64 and arm64,
  and the two packages always have matching versions;
- sets `CHROME_BIN=/usr/bin/chromium` and `CHROMEDRIVER_PATH=/usr/bin/chromedriver`;
- downloads `kubectl` for the build architecture (`TARGETARCH`) instead of always amd64;
- no longer sets `DISPLAY`, and [`entrypoint.sh`](../../ui-test/entrypoint.sh) runs `unset DISPLAY` before
  starting Java.

No Java changes were needed. `BaseTestUtil` already looks for `/usr/bin/chromium` and
`/usr/bin/chromedriver`, and passes `--headless` (instead of `--headless=new`) when the binary is
Chromium.

The same image now runs natively on both amd64 (GitHub's `ubuntu-latest`) and arm64.

---

## Other changes needed for the UI tests

### Every service uses the host network

All services run with `network_mode: host`, so `localhost:<port>` is the same address for the
browser, the test runners and the containers. There are no Compose service names to resolve.

This matters for DPoP. eSignet validates the proof's `htu` against the PAR endpoint it advertises
in discovery (`http://localhost:3000/v1/esignet/oauth2/par`), and the mock relying party signs
`htu` with the URL it posts to. Both must be the same string, and the relying party must be able to
reach it, so everything uses `http://localhost:3000`.

Ports: `5455` database (`postgres -p 5455`), `8082` mock identity, `8080` eSignet, `3000`
esignet-ui, `8888` mock RP service, `5000` mock RP UI. They must be free on the host.

The UI test URLs are:

```yaml
baseurl: http://localhost:5000/
eSignetbaseurl: http://localhost:3000/
```

### Images are built by Compose

`esignet`, `esignet-ui` and `ui-test` have a `build:` context and `pull_policy: build`:

```yaml
image: ui-test:ci
pull_policy: build
build: ./../ui-test
```

Every `docker compose up` rebuilds them from the checked-out source. Unchanged layers come from
cache, so this is quick, and a stale local image (for example one still built with amd64 Google
Chrome) is never reused.

`esignet` and `esignet-ui` are multi-stage builds that compile from source. `ui-test` is not: its
Dockerfile copies `target/uitest-esignet-*-jar-with-dependencies.jar`, so the jar has to be built
first.

### Clean volumes on every run

Postgres keeps its data in a Docker volume, and Compose keeps anonymous volumes when it recreates a
container. Leftover data breaks esignet: the database still holds key aliases from an earlier
esignet container, while a new container starts with an empty keystore, and esignet exits with
`pkcs12: certificate alias "..." not found`.

Each CI job runs on a new GitHub-hosted runner, so it starts with no containers or volumes, and it
removes its own at shutdown. When running locally or on a reused machine, do this before every run:

```bash
docker compose -f docker-compose/ci/docker-compose.yaml down -v --remove-orphans
```

| Command | What it removes |
|---|---|
| `down -v --remove-orphans` | This stack's containers and their volumes, plus containers of services no longer in the compose file |
| `up --renew-anon-volumes` | Gives any recreated container a new, empty anonymous volume instead of reusing the old one |

Do not use `docker volume prune -af` for this: it also deletes other projects' unused volumes.

### Building the ui-test jar

The jar is built with `mvn package`, not `install`:

```bash
mvn -B -U package -DskipTests -Dgpg.skip=true -Dmaven.gitcommitid.skip=true -s "$GITHUB_WORKSPACE/settings.xml"
```

- The shade plugin produces the `-jar-with-dependencies.jar` in the `package` phase, which is all the
  Docker build needs. `install` would also run `verify` (GPG signing) and copy the jar into
  `~/.m2`, which nothing uses.
- `-DskipTests`: this project's tests are the UI suite itself, which can only run once the stack is up.
- `-s settings.xml` uses the same repositories as the `build-uitest-esignet-local` job
  (`central.sonatype.com`, `repo.danubetech.com`).

---

## Test reports

Every suite writes reports that its job copies out of the container after the run:

| Suite | Path in container | Artifact |
|---|---|---|
| API | `/home/esignet/test-report` | `esignet-api-test-report` |
| API on MySQL | `/home/esignet/test-report` | `esignet-api-mysql-test-report` |
| Conformance | `/home/esignet/test-report` | `esignet-conformance-test-report` |
| UI | `/home/mosip/test-output` | `esignet-ui-test-report` |

For each suite the job:

1. replaces `:` in file names with `_` (artifact names cannot contain `:`);
2. prints every report file name in the log and on the run's **Summary** page;
3. zips the folder and uploads the zip as the artifact. GitHub zips artifacts again on download, so
   the downloaded file contains the report zip.

The UI report's file name includes the counts, so the Summary page shows the result without
downloading anything:

```
EsignetUi-<env>-<lang>-<timestamp>-T-<total>-P-<passed>-F-<failed>-S-<skipped>-KI-<known issues>.html
```

---

## Running it locally

Prerequisites: Docker with Compose v2, JDK 21 and Maven. On **Docker Desktop**, host networking
must be turned on (Docker Desktop 4.34+, *Settings → Resources → Network → Enable host
networking*). Without it, `localhost` inside a container does not reach the other services.

From the repository root:

```bash
# 1. Build the ui-test jar
(cd ui-test && mvn -B package -DskipTests -Dgpg.skip=true -Dmaven.gitcommitid.skip=true)

# 2. Remove containers and volumes left from an earlier run
#    (only this stack's; do not use `docker volume prune -af` locally)
docker compose -f docker-compose/ci/docker-compose.yaml down -v --remove-orphans

# 3. Start the stack and wait until everything is healthy
docker compose -f docker-compose/ci/docker-compose.yaml up -d --wait --renew-anon-volumes \
  database mock-identity-system esignet esignet-ui mock-relying-party-service mock-relying-party-ui

# 4. Run the API tests
docker compose -f docker-compose/ci/docker-compose.yaml up --exit-code-from apitest apitest

# 5. Run the UI tests
docker compose -f docker-compose/ci/docker-compose.yaml up --exit-code-from ui-test ui-test

# 6. Copy the reports out, then tear everything down including volumes
docker cp apitest:/home/esignet/test-report/. ci-reports
docker cp uitest:/home/mosip/test-output/. ui-reports
docker compose -f docker-compose/ci/docker-compose.yaml down -v --remove-orphans
```

To run the API tests with eSignet on MySQL, tear the stack down first, then add the override file to
every command and start `database-mysql` too:

```bash
export COMPOSE_FILE=docker-compose/ci/docker-compose.yaml:docker-compose/ci/docker-compose.mysql.yaml
docker compose up -d --wait --renew-anon-volumes \
  database database-mysql mock-identity-system esignet esignet-ui
APITEST_SURFACES=api,e2e docker compose up --no-deps --exit-code-from apitest apitest
docker compose down -v --remove-orphans
unset COMPOSE_FILE
```

Quick checks once the stack is up:

```bash
curl http://localhost:8080/health                                          # ok
curl -o /dev/null -w "%{http_code}\n" http://localhost:3000/               # 200
curl -o /dev/null -w "%{http_code}\n" http://localhost:3000/v1/esignet/.well-known/openid-configuration  # 200
curl -o /dev/null -w "%{http_code}\n" http://localhost:5000/               # 200
```

---

## Troubleshooting

### `Unable to receive message from renderer` / `session deleted as the browser has closed the connection`

Check that the ui-test image matches the host architecture and uses Chromium:

```bash
docker image inspect ui-test:ci --format '{{.Os}}/{{.Architecture}}'
docker run --rm --entrypoint bash ui-test:ci -c 'uname -m; chromium --version; chromedriver --version'
```

If the image is `linux/amd64` on an arm64 host, or shows Google Chrome, it is an old image. Rebuild
with `docker compose -f docker-compose/ci/docker-compose.yaml build ui-test`.

### `exec /home/mosip/entrypoint.sh: no such file or directory`

The entrypoint script has Windows (CRLF) line endings, so the `#!/bin/bash` line is not recognised.
This happens on Windows checkouts with `core.autocrlf=true`; the files are stored with LF in Git and
CI is not affected. Convert the working copy back to LF and rebuild:

```bash
sed -i 's/\r$//' esignet-service/docker-entrypoint.sh ui-test/entrypoint.sh oidc-ui/configure_start.sh
```

### esignet exits with `pkcs12: certificate alias "..." not found`

The database still holds key aliases from a previous esignet container, while the recreated
container starts with an empty keystore at `/opt/mosip/test.pfx`. Remove the stack together with
its volumes and start again:

```bash
docker compose -f docker-compose/ci/docker-compose.yaml down -v --remove-orphans
```

The problem appears when only esignet is recreated (for example by `up` after a rebuild) while the
old Postgres container and its data stay. Taking the whole stack down fixes it; `-v` also deletes
the old volumes so they do not pile up. CI removes residual containers and volumes before every
run (see [Clean volumes on every run](#clean-volumes-on-every-run)).

### `Shaded uitest-esignet jar not found` or the ui-test image fails to build

`ui-test/target/uitest-esignet-*-jar-with-dependencies.jar` is missing. Run the Maven build from
step 1 of [Running it locally](#running-it-locally) before building the image.

### UI tests cannot reach `localhost:3000` / `localhost:5000`

Host networking is not enabled in Docker Desktop (see the prerequisites in
[Running it locally](#running-it-locally)). On Linux it works without any setting.
