# 🧪 eSignet UI Automation Framework

## 🚀 Overview

This project is a UI automation testing framework for **eSignet**, built using **Cucumber**, **TestNG**, and **Selenium WebDriver**, with support for **BrowserStack** and **parallel execution**.

## 🔍 What is eSignet?

eSignet is a reference identity and authentication platform developed under the [MOSIP](https://www.mosip.io) project. It demonstrates how authentication and consent mechanisms can be implemented for foundational ID systems.

This framework enables automated testing of eSignet's UI features and flows across multiple browsers and devices to ensure consistent and reliable behavior.

---

## 🧪 Features

- ✅ Cucumber BDD support (`.feature` files)
- ✅ TestNG parallel execution
- ✅ BrowserStack integration for cross-browser/device testing
- ✅ Seamless switching between local and cloud runs
- ✅ Configurable via `config.properties`
- ✅ Generates reports in **HTML**, **JSON**, and **Extent** format
- ✅ Automatically picks up scenarios for different browsers using scenario names or tags

---

## ⚙️ Technologies Used

- Java
- Maven
- Selenium WebDriver
- Cucumber
- TestNG
- BrowserStack (optional)
- Extent Reports

---

## 📁 Project Structure

```
project-root/
├── src/
│   ├── main/
│   │   ├── java/
│   │   │   ├── base/            # Base classes (WebDriver setup)
│   │   │   ├── constants/       # Class for constants
│   │   │   ├── pages/           # Page Object classes
│   │   │   ├── stepdefinitions/ # Cucumber step definitions
│   │   │   ├── runners/         # TestNG-Cucumber runner classes
│   │   │   ├── utils/           # Utility classes
│   │   └── resources/
│   │       ├── featurefiles/    # Cucumber feature files
│   │       ├── config.properties# Central config file
│   │       ├── config.properties# Central config file
│   │       ├── extend.properties# Extend report property file
│   └── test/
│ 
├── testNgXmlFiles/             # Optional TestNG XML suites
├── pom.xml
└── README.md
```

---

## 🔧 Configuration (`config.properties`)

```properties
baseurl=<base_environment_url> # e.g., https://healthservices-mock.es-qa1.mosip.net/
runOnBrowserStack=true/false
runMultipleBrowsers=true/false
threadCount=1             # See "Known gaps" - parallel scenario execution (>1) is not currently safe
browser=chrome                # Used when runMultipleBrowsers is false
browsers=chrome,edge          # Used when runMultipleBrowsers is true
browserstack_username=<your_browserstack_username>
browserstack_access_key=<your_browserstack_key>
localeUrl=<locale_base_url> # e.g., https://eSignet-mock.es-qa1.mosip.net/
runLanguage=eng,khm,hin   # Languages to test, can be single value and comma-separated for more languages
eSignetbaseurl=<eSignet_base_environment_url> # e.g., https://eSignet-mock.es-qa1.mosip.net/
oidcClientId=             # Pre-existing OIDC client for the default scenarios; blank = create one per run

# Pre-existing identity overrides - when set, skip the corresponding prerequisite API call
# instead of creating a fresh identity/client. See "Login identity sourcing" below.
uin=                      # Pre-existing UIN (mosipid); comma-separated for multiple
mockUin=                  # Pre-existing mock-identity-system individualId
uinPhoneNumber=           # Local number only, no country code - overrides the login phone directly
```

---

## 🔌 Plugin modes

The plugin is **auto-detected** from the eSignet server's actuator (`EsignetUtil.getPluginName()` /
`isSunbirdAuthenticatorActive()`) — there is no config property to set.

| Mode | Identity source | Client creation |
|------|------------------|------------------|
| `mosipid` | Real ID Repository identity, created by the `AddIdentity` prerequisite | Default client: partner/policy chain ending in `OIDCClient` (`/v1/partnermanager/oidc/client`). Purpose-type/PAR clients: same `OIDCClientV3MOCK` `/v1/esignet/client-mgmt/client` path as mock |
| `mock` | MOSIP mock-identity-system, created by `AddIdentityMock` | `OIDCClientV3MOCK`, `/v1/esignet/client-mgmt/client` |
| `mock` + Sunbird RC-backed | Same as `mock` | `/v1/esignet/client-mgmt/oauth-client` (V3 500s against Sunbird) + `CreatePolicySunBirdR`, a registry policy used as KBI credentials |

Prerequisites specific to one plugin are skipped for the others automatically (`EsignetUtil.isTestCaseValidForExecution`), so the same `esignetPrerequisiteSuite.xml` runs unmodified regardless of which plugin the server turns out to be.

Mock MDS biometric login uses the tracked Mock SBI fixture `certs/device-dsk-partner.p12` (copied at runtime to `device-dsk-partner.p12` because Mock SBI expects that filename). For `pluginToExecute=mosipid`, the suite prefers `certs/device-dsk-partner-mosipid.p12` (also tracked and packaged into the JAR/Docker image) so Rancher biometric runs verify against the mosipid IDA trust chain; override with `mdsP12Path` when a deployment needs a different keystore. `MockMdsManager` rewrites Mock SBI `keyalias` to match the selected p12 (`keyalias` for mock, `device` for mosipid) and seeds `Biometric Devices/*/Keys/mosip-ida.cer` from `certs/ida-fir-released.cer` when those files are missing.

Rancher/Docker can override baked `config.properties` defaults with JVM `-D` / `JAVA_EXTRA_OPTS` for at least: `pluginToExecute`, `sunbirdAuthenticatorActive`, `esignetActuatorEnabled`, `useMockMds`, `mdsP12Path`, `idaFirCertificate`, `runDocker`, `headless`, `runOnBrowserStack`.

## 🪪 Login identity sourcing

Most scenarios don't sign up through the UI — they log in with an identity the `AddIdentity`/`AddIdentityMock` prerequisite already created:

- `EsignetUtil.getPrerequisiteRegisteredPhoneNumber()` is the single source every `"user enters Registered mobile number..."` step reads from. `uinPhoneNumber` (if set) short-circuits it entirely; otherwise it reads the prerequisite's cached identity, plugin-appropriate.
- Exactly **one** scenario (`"Verify user completes registration process"`, tagged `@registrationProcess`, in `ConsentPage.feature`) does a real signup through the UI and then logs in with that freshly-created identity. It's skipped automatically if the signup service isn't reachable in this environment (`EsignetUtil.isSignupServiceDeployed()`).
- `mosipid` and `mock` submit different values as the login identifier: `mosipid` logs in with the identity's `phone` attribute; the mock-identity-system's OTP lookup only recognizes an exact `individualId` match (its `phone` field is an independent, unrelated random value), so mock logs in with `individualId` instead.
- Phone numbers from either identity source are generated in E.164 format (country code included, required by the identity-creation API) but the login field expects the local number only — `EsignetUtil.stripCountryCode()` derives and strips the country code live from the relevant schema regex rather than hardcoding a country.

---

## 👛 Wallet login (OpenID4VP)

The `LoginWithWallet*.feature` files cover login with a digital wallet (parent story #2563, automation task #2812).
A phone wallet cannot be driven from Selenium, so the scenarios drive the real eSignet UI in the browser and play the
phone in code: `utils/WalletSimulator.java` is a small OpenID4VP wallet that fetches the signed request object, builds an
SD-JWT VC presentation signed with a test issuer key, encrypts it to the verifier's key and posts it. The happy path is:

1. The browser opens the wallet option (`#acr_wallet`) and shows the QR view. The test records the `flow/execute` responses to
   read the wallet link (`openid4vp://...&request_uri=...`) instead of decoding the QR image.
2. The wallet fetches the request object and posts a presentation of a credential for the registered individual.
3. The wallet exchanges the `response_code` it got (with the request's `state`) for the one-time user code, the way the phone
   page does (`POST /openid4vp/response-code`, no `binding`, so it counts as a different device).
4. The browser types that code into the six boxes on the desktop, then the existing consent and relying party steps finish the login.

Everything on the screens is located by the `data-testid` attributes of the oidc-ui components. The QR component also
publishes the screen it shows in `data-screen` (waiting, scanned, received, verifying, failed, expired, offline).

**Feature files** (each scenario is tagged with its QA test case number, for example `@TC_GH-2563_UI_16`):

| File | Covers |
|------|--------|
| `LoginWithWallet.feature` | Happy path: correct user code logs the user in on a different device (UI_14, UI_21, UI_47). |
| `LoginWithWalletWaitView.feature` | Wallet option shown, QR with a decreasing countdown and no refresh option, wait-view messages, no wallet option when the request leaves out the wallet ACR, status polling, QR expiry, a request opened and never answered, offline banner (UI_01, 02, 03, 06, 07, 08, 09, 10). |
| `LoginWithWalletUserCode.feature` | Wrong code then correct, wrong codes until the attempts run out, expired code, code entered just before expiry, refused characters and incomplete codes (UI_15 to 19, plus UI_30 and UI_49 which use the same flow). |
| `LoginWithWalletCredentialChecks.feature` | Decline, no matching credential, second wallet on the same QR (UI_22, 23, 31); changed claim, untrusted issuer, wrong credential type, unknown individual, blocked user (UI_24, 26, 27, 28, 29). |
| `LoginWithWalletPhonePage.feature` | The code page the phone browser shows, opened in a second tab: content, a changed link, a link used twice, and the same-device case where the login finishes without a code (UI_11, 12, 20). |

Code: `stepdefinitions/LoginWithWalletStepDefinition.java` (all wallet steps), `stepdefinitions/WalletScenarioHooks.java`,
`pages/WalletLoginPage.java`, `utils/WalletSimulator.java` (which can also build broken credentials), `utils/WalletUiParsers.java`
(small pure helpers).

### What the environment under test needs

1. **A client that offers the wallet.** Its `authContextRefs` include `mosip:idp:acr:linked-wallet`, and the authorize request
   asks for that ACR (the suite's default ACR list does).
2. **A wallet row** in `verifier_client_config`, with the `id` the flow node uses (`MOSIP_ESIGNET_OPENID4VP_VERIFIER_ID`).
   See `docker-compose/README.md` ("Linked-wallet (OpenID4VP) login") for example rows and `docs/configuration.md` section 13.
   Two settings of that row matter to the tests:
   - `individual_id_claim`: set `walletIndividualIdClaim` to the same name (the local guide uses `uin`).
   - Trusted issuers. Either the row turns the check off (`additional_config` = `{"enforce_trusted_issuer":false}`, the local
     testing row in the guide: any issuer is accepted), or the check is on and the simulator's issuer must chain to a CA listed in
     the row's `trusted_issuers` (the CA's `<thumbprint>.pem` sits in the trusted issuers directory). Only the second setup can
     show that an untrusted issuer is refused: see `walletTrustedIssuerEnforced` below.
3. **A keystore for the simulator**: a PKCS12 file with an EC P-256 key and certificate. The suite ships a **test-only,
   self-signed** one inside the jar (`certs/wallet-issuer.p12`, alias `wallet-issuer`, password `changeit`, valid to 2031), and
   the defaults of `walletIssuerKeystorePath`, `walletIssuerKeystorePassword` and `walletIssuerKeyAlias` point at it, so nothing
   has to be set for an environment that does not enforce trusted issuers. It signs fake credentials and nothing else. **Never
   register it as a trusted issuer in an environment that matters**: anyone with this repository could then mint credentials that
   environment accepts. To use another key, point the three settings at your own file, for example one made with
   `keytool -genkeypair -alias wallet-issuer -keyalg EC -groupname secp256r1 -sigalg SHA256withECDSA -validity 1825 -dname "CN=Wallet Test Issuer" -ext "SAN=dns:wallet-test-issuer.local" -storetype PKCS12 -keystore wallet-issuer.p12 -storepass <password>`
   and keep that file outside the repository. The `SAN=dns:` name is what `walletIssuer` must point at (here
   `walletIssuer = dns:wallet-test-issuer.local`, the default): eSignet's verifier rejects a credential whose `iss` does not name
   its issuer certificate, so a certificate without a SAN cannot work. For another name, change both.
4. **An identity the wallet can log in as**: `walletIndividualId` (a UIN known to the identity system), or leave it blank to use
   the prerequisite identity (`mockUin` / `uin`).

### Settings (`config.properties`, section "Wallet login")

| Setting | Default | Meaning |
|---|---|---|
| `walletLoginEnabled` | `false` | Scenarios tagged `@walletLogin` run only when `true`, so a build without wallet login is not turned red. Can be passed with `-D`. |
| `runPendingWalletScenarios` | `false` | Scenarios tagged `@walletPending` also need this. Everything except the happy path is `@walletPending` until it has been proven on the target environment. Can be passed with `-D`. |
| `runKnownGapScenarios` | `false` | Scenarios tagged `@waitingForBackend` check what the UI is built to show but the backend does not send yet (attempts left, user code countdown). They document the gap; set `true` to run them. Can be passed with `-D`. |
| `walletTrustedIssuerEnforced` | `false` | `true` only when the row enforces trusted issuers and the simulator's issuer is registered: enables `@needsTrustedIssuerCheck` (UI_26). |
| `walletMaxCodeAttempts` | `2` | Wrong user codes that end the login. The story and the backend say 2, the QA sheet says 3. |
| `walletIssuerKeystorePath` / `Password` / `Alias` | `certs/wallet-issuer.p12` / `changeit` / `wallet-issuer` | The simulator's issuer key: the bundled test-only keystore unless you point these elsewhere (see above). |
| `walletIssuer` | `dns:wallet-test-issuer.local` | The credential's `iss`. eSignet's verifier accepts it only when it names the issuer certificate: `dns:<a DNS name of the certificate>`, or a URI equal to a URI name of the certificate. Must match the keystore in use. |
| `walletIndividualIdClaim` / `walletIndividualId` | `uin` / blank | Claim that carries the individual ID, and the individual ID itself. |
| `walletResponseCodeEndpoint` | `/openid4vp/response-code` | Where the phone page exchanges the response code. |
| `walletCodePageOrigin` | blank | Origin that serves the code page when it differs from the one in the wallet's redirect (a local setup with the UI and the backend on different ports). Blank = open the redirect as it is. |
| `walletBlockedIndividualId` | blank | An individual ID the policy check refuses. Blank = the scenario tagged `@needsBlockedUser` (UI_29) is skipped. |
| `walletExpectedClientName` | blank | Asserts `client_metadata.client_name` of the request. Blank = not asserted: the backend leaves the name out when it is a translatable reference. |
| `walletUiWaitSeconds`, `walletQrExpirySeconds`, `walletUserCodeExpirySeconds`, `walletPollMinMillis`, `walletPollMaxMillis` | see file | Waits and fallback timings. |
| `walletMsg.*` | English texts of `esignet-service/data/i18n/en.yaml` | Texts the scenarios look for. A blank value means "not asserted". Only checked on an English run. |

Other tags: `@qaSheetDiffers` marks a scenario that checks what the UI does today where the QA sheet expects something else;
`@slow` waits for a real countdown; `@walletOffline` switches the browser offline; `@waitingForBackend` marks a scenario that
checks what the UI is built to show but the backend does not send yet (runs only with `runKnownGapScenarios=true`);
`@needsBlockedUser` needs `walletBlockedIndividualId`; `@needsTrustedIssuerCheck` needs `walletTrustedIssuerEnforced=true`.
Scenarios whose tag condition is not met are skipped with the reason in the report, not failed.

### Where do I set what?

| What | Where |
|---|---|
| Defaults for everyone (timeouts, message texts, features off) | `config.properties` in the repository |
| Per-environment values (base URL, client, keystore, individual ID) | Environment variables named like the setting (the Helm chart turns every key of `uitestrig.configMap` and the secret into one; this works for every key that exists in `config.properties`), or a properties file given with `-Dconfig.override=<file>`. `-D` options only work for the few settings the suite overlays itself: `walletLoginEnabled`, `runPendingWalletScenarios`, `runKnownGapScenarios`, `featureFilesToExecute`, `headless`, `pluginToExecute` and the other keys listed under Configuration |
| Your own machine only (localhost, visible browser, your UIN) | a private `.properties` file outside the repository, passed with `-Dconfig.override=<file>`; it is layered on top of `config.properties`, so no rebuild is needed when you change it.|

Settings that adapt the suite to an environment, all blank by default (blank = the suite's usual behaviour):
`authorizeRedirectUri` (the redirect URI exactly as the client registered it), `authorizeUseCodeChallenge` (`true` for clients that
require PKCE), `chromeExtraArguments` (extra Chrome flags, for example `--disable-web-security` when the UI and the backend run on
different ports locally; never needed on a deployed environment).

### Running

```
mvn clean install "-Dgpg.skip=true" "-Dmaven.gitcommitid.skip=true"
java "-Dconfig.override=<your file>" -jar target/uitest-esignet-2.0.0-SNAPSHOT-jar-with-dependencies.jar
```

Choose what runs with `featureFilesToExecute` (for example `LoginWithWallet`), and add `runPendingWalletScenarios=true` for the rest.

**Unit tests.** `src/test/java/utils` checks, with no server or browser, what `WalletSimulator` builds, the way a real verifier
would (signatures, digests, key binding, decryption), and the small helpers. They are skipped by default like every other
surefire run in this module; run them with `mvn test -DskipTests=false`.

**Not automated:** cases that need a real phone or the real Inji app, and cases that need something the environment does not
have yet (for example a status list for revoked credentials, or a user the policy check blocks).

---

## 🔐 PAR & DPoP

### How the authorize URL is built

Scenarios reach the eSignet login page in one of two ways, decided in `BaseTest`:

| Flow | Used by | How the URL is built |
|------|---------|----------------------|
| **Direct (non-PAR)** | All scenarios by default | Every OIDC parameter is passed in the `/authorize` query string. No `client_assertion` is needed, since the client is not authenticated on this browser-facing leg. |
| **PAR** | Scenarios tagged `@PAR`, and *all* scenarios if the environment mandates PAR | Parameters are POSTed to `/oauth/par` (authenticated with a `client_assertion` JWT), and the returned `request_uri` is passed to `/authorize`. |

### PAR detection

PAR support is read from the eSignet discovery document, fetched from the configurable
`esignetWellKnownEndPoint` (Thunder/eSignet-go default: `/v1/esignet/.well-known/oauth-authorization-server`;
classic eSignet: `/v1/esignet/oidc/.well-known/openid-configuration`) — there is no config flag for
PAR itself, since the environment is the authoritative source:

- `pushed_authorization_request_endpoint` present → PAR is **available**
- `require_pushed_authorization_requests: true` → PAR is **mandated for every client**, so even
  clients that don't request it must use PAR (the direct flow is rejected server-side by
  `AuthorizationServiceImpl#assertPARRequiredIsFalse`). The suite falls back to PAR for all
  scenarios in this case.

`@PAR`-tagged scenarios are **skipped** when PAR is not supported. To skip them for any other
reason, filter by tag: `-Dcucumber.filter.tags="not @PAR"`.

### Client creation

A client that sets `require_pushed_authorization_requests: true` in its `additionalConfig` is
*forced* down the PAR flow — driving it through a direct `/authorize` URL fails with
`invalid_request`. The suite therefore creates two kinds of clients
(`esignetUI/CreateClientMock/CreateOIDCClient.yml`):

- **Default / purpose-type clients** — no PAR flag, usable with either flow.
- **`ESignetUI_CreateOIDCClient_par_required_Smoke_sid`** — sets
  `require_pushed_authorization_requests: true`, used by `@PAR` scenarios. It has its own template
  (`CreateOIDCClientPar.hbs`) and its own keypair, since reusing another client's public key would
  be rejected with `DUPLICATE_PUBLIC_KEY`.

### ⚠️ DPoP is intentionally not enabled

`dpop_bound_access_tokens: true` is **not** set on any client the UI suite drives a browser login
through. The token exchange is performed by the relying party (the demo health-services app), not by
the test. eSignet rejects a token request with `invalid_request` when the transaction is DPoP-bound
but no DPoP header is present (`OAuthServiceImpl`), so flagging the client would break the login flow
at the redirect back to the RP. DPoP is covered in **api-test**, which controls the token call
itself.

### Known gap

There are currently **no PAR- or DPoP-specific UI scenarios**. The plumbing above exists, but no
scenario is tagged `@PAR` yet, so the PAR-mandated client is created but never exercised. Scenarios
worth adding:

- PAR happy path (login end-to-end with the PAR-mandated client).
- PAR enforcement (negative): drive the PAR-mandated client through a direct `/authorize` URL and
  assert the request is rejected.
- `request_uri` single-use and expiry (`expires_in` is 60s) behaviour.

---

## 🧱 Pre-requisites

### Common Requirements
- JDK 21
- Maven 3.6.0 or higher
- BrowserStack account (for cross-browser testing)

### Windows
- Git Bash 2.18.0 or higher
- Ensure `settings.xml` is present in the `.m2` folder

### Linux
- Ensure `settings.xml` is in:
  - Maven's default `/conf` directory
  - `/usr/local/maven/conf/`

---

## 🚀 Getting Started

### 1. Access the Test Automation Code

#### 📥 Via Browser
1. Clone or download from [GitHub](https://github.com/mosip/esignet)
2. Unzip contents locally
3. Open terminal (Linux) or command prompt (Windows)

#### 🐙 Via Git Bash
```bash
git clone https://github.com/mosip/esignet
```

---

### 2. Build the Project

Navigate to the test directory:

```bash
cd ui-test
```

Build the project:

```bash
mvn clean install -Dgpg.skip=true -Dmaven.gitcommitid.skip=true
```

---

### 3. Execute the Test Automation Suite

#### ▶️ Using JAR
```bash
cd target/
java -Denv.endpoint="$ENV_ENDPOINT" -Denv.testLevel="smoke" -jar uitest-esignet-*.jar
```

> ⚠️ **`-Denv.testLevel=smoke` is required.** Without it, `apitest-commons`'s
> `AdminTestUtil.getYmlTestData()` NPEs on a null `testLevel` while filtering each yml's
> testcases (every testcase in this module is tagged `_Smoke_`). The failure happens inside
> a TestNG `@DataProvider`, so it's swallowed silently — every prerequisite testcase (client,
> policy, partner creation, etc.) produces zero rows instead of throwing, and every downstream
> scenario then skips with `required field is empty $ID:...$` instead of a clear error.

#### 🧩 Using Eclipse IDE

1. **Install Eclipse**  
   [Download Eclipse](https://www.eclipse.org/downloads/)

2. **Import Maven Project**  
   - `File > Import > Maven > Existing Maven Projects`  
   - Select the `ui-test` folder

3. **Build the Project**  
   - Right-click project > `Maven > Update Project`

4. **Configure Run**  
   - `Run > Run Configurations > Java Application > New`  
   - **Main class**: `runners.Runner`  
   - **VM Arguments**:
     ```bash
     -Denv.endpoint=<base_env> -Denv.testLevel=smoke
     ```

5. **Run the Configuration**  
   - Click **Run** or **Debug** (for breakpoints)

6. **View Test Results**  
   - Results will appear in `ui-test/test-output`

---

## ☁️ Run on BrowserStack

- Set `runOnBrowserStack=true` in `config.properties`
- Ensure BrowserStack credentials are correctly set

---

## 🧵 Thread Management

- Managed via `threadCount` in `config.properties` — the prerequisite suite (`esignetPrerequisiteSuite.xml`) always runs sequentially regardless of this value; it's only read by `runners.Runner`'s Cucumber `@DataProvider` for the scenario suite (`TestNg.xml`).
- ⚠️ **`threadCount > 1` is not currently safe.** `AdminTestUtil`'s dependency-report bookkeeping (`consumers`/`globalConsumersList`/`currentTestCaseName` in the `apitest-commons` dependency) is shared, non-thread-safe static state with no per-scenario isolation, and nearly every scenario hits it via `replaceIdWithAutogeneratedId()` while resolving its client ID in `BaseTest`. Running in parallel reliably produces `ArrayIndexOutOfBoundsException`s from concurrent mutation of the same shared list. Fixing it requires changes in `apitest-commons`, outside this module — keep `threadCount=1` until that's addressed upstream.
- The same hazard extends into module-owned code: `BaseTest.createExtentTestForScenario` clears `ClaimsUtil.cachedRenderedAuthFactors` (a static field) and `BaseTest.beforeAll` assigns `AdminTestUtil.currentTestCaseName` and the static `BasePage.authorizeUrl`. With parallel scenarios these process-wide fields can be overwritten mid-scenario by another thread, producing a wrong authorize URL, wrong cached auth factors, or a wrong dependency-report key with no error at the point of corruption. Treat these as additional `threadCount > 1` blockers alongside the `apitest-commons` state above.

---

## 🧪 Tags Support

Run scenarios with specific tags:

```bash
cd target/
java -Denv.endpoint="$ENV_ENDPOINT" -Denv.testLevel="smoke" -Dcucumber.filter.tags="@smoke" -jar uitest-esignet-*.jar
```

Or configure in runner class:

```java
@CucumberOptions(tags = "@regression")
```

Tags that change how a scenario is set up (rather than just selecting it):

| Tag | Effect |
|-----|--------|
| `@PAR` | Runs the scenario through the PAR flow using the PAR-mandated client. Skipped when the environment does not support PAR. See [PAR & DPoP](#-par--dpop). |
| `@PurposeLogin`, `@PurposeLink`, `@PurposeVerify`, `@PurposeNone`, `@NoPurpose`, `@NoTitleAndSubTitle`, `@EmptyTitleAndSubTitle`, `@SingleAuthFactor` | Use a purpose-type-specific OIDC client instead of the default one. Those clients are created via `/v1/esignet/client-mgmt/client` for both `mock` and `mosipid` (self-skipped only on a Sunbird RC-backed server, which has no V3 counterpart). |
| `@registrationProcess` | Marks the one real signup-through-the-UI scenario. Skipped automatically if the signup service isn't reachable in this environment. See [Login identity sourcing](#-login-identity-sourcing). |

---

## 📊 Reports

- `target/cucumber.html` – Cucumber native HTML report  
- `target/cucumber.json` – JSON report  
- `test-output/extent-report.html` – Extent report

---

## 🌍 BrowserStack Notes

- Use scenario names like: `Login - chrome`, `Login - firefox`
- Or use tags like `@chrome`, `@firefox`
- The framework maps capabilities accordingly

---

## 💡 Tips

- If tests hang or report 0 tests:
  - Check scenario naming and browser mapping
  - Log scenario names using an overridden `scenarios()` method
  - Set thread name for debugging:
    ```java
    Thread.currentThread().setName(pickle.getPickle().getName());
    ```

---

## 🔧 Troubleshooting

### Redirect URI mismatch (`request_uri_error` / "Sign-in form is not available")

When using a **pre-provisioned OIDC client** (`oidcClientId` set and `runPrerequisiteSuite=false`), the client's
`redirect_uris` in the eSignet database must **exactly** match what the suite sends on every `/authorize` and PAR
request:

```
<baseurl>userprofile
```

For the esqa Thunder environment that is:

```
https://healthservices-go.esqa.mosip.net/userprofile
```

(note the **s** in `healthservices` — a common typo is `healthservice-go`, which will fail).

**Symptoms**

| What you see | Where |
|--------------|-------|
| `error=request_uri_error` — "Failed to get Request URI" | Relying party (health-services portal) after PAR |
| "Sign-in form is not available at the moment" | eSignet `/signin` page |

**Fix via Postman**

Use the `Patch OIDC client` request in `postman-collection/eSignet.postman_collection.json` (`OIDC Client Mgmt → Mock`).

1. **Get Auth token** — `Mock → Get Auth token` (Keycloak client credentials; needs `update_oidc_client` scope).
2. **Get CSRF token** — `Mock → Get CSRF token`.
3. Set environment variables:

   | Variable | Value (esqa example) |
   |----------|----------------------|
   | `url` | `https://esignet-go.esqa.mosip.net` |
   | `iam_url` | `https://iam.esqa.mosip.net` |
   | `client_id` | `Test-postman-client15` |
   | `redirection_url` | `https://healthservices-go.esqa.mosip.net/userprofile` |

4. **Patch OIDC client** — `PATCH {{url}}/v1/esignet/client-mgmt/client/{{client_id}}`

   Headers: `Authorization: Bearer {{authtoken}}`, `X-XSRF-TOKEN: {{csrf_token}}`

   Minimal body (only `redirectUris` needs to change; PATCH updates provided fields only):

   ```json
   {
       "requestTime": "2026-09-02T09:00:00.000Z",
       "request": {
           "redirectUris": [
               "https://healthservices-go.esqa.mosip.net/userprofile"
           ]
       }
   }
   ```

   Or use the collection's full PATCH body and set `redirection_url` as above — it also sends `encPublicKey`
   (generated by the pre-request script) and the remaining client fields.

5. Expect HTTP 200 with `"status": "ACTIVE"` in the response. Re-run the UI suite — no `config.properties` change needed.

**Prevention**

- Keep `baseurl` aligned with the RP's actual hostname before creating or patching any OIDC client.
- Or leave `oidcClientId` blank, set `runPrerequisiteSuite=true`, and let the prerequisite suite create a client
  with the correct `$ESIGNET_REDIRECT_URI$` (`baseurl` + `userprofile`) on every run.

---

## 🧾 References

- [MOSIP Docs – eSignet](https://docs.mosip.io/)
- [BrowserStack Documentation](https://www.browserstack.com/docs)
- [Cucumber with TestNG Guide](https://cucumber.io/docs/testng-integration/)