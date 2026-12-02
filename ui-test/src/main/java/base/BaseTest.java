package base;

import java.io.BufferedReader;
import java.io.File;
import java.io.IOException;
import java.io.InputStreamReader;
import java.lang.reflect.Field;
import java.net.HttpURLConnection;
import java.net.URI;
import java.net.URL;
import java.text.SimpleDateFormat;
import java.time.Duration;
import java.util.Base64;
import java.util.Date;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.json.JSONObject;
import org.openqa.selenium.Dimension;
import org.openqa.selenium.JavascriptExecutor;
import org.openqa.selenium.WebDriver;
import org.openqa.selenium.remote.RemoteWebDriver;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.testng.SkipException;

import com.aventstack.extentreports.Status;
import com.aventstack.extentreports.cucumber.adapter.ExtentCucumberAdapter;

import io.cucumber.java.After;
import io.cucumber.java.AfterAll;
import io.cucumber.java.Before;
import io.cucumber.java.BeforeAll;
import io.cucumber.java.BeforeStep;
import io.cucumber.java.Scenario;
import io.cucumber.plugin.event.PickleStepTestStep;
import io.cucumber.plugin.event.TestCase;
import io.cucumber.plugin.event.TestStep;
import io.mosip.testrig.apirig.testrunner.BaseTestCase;
import io.mosip.testrig.apirig.utils.AdminTestUtil;
import io.mosip.testrig.apirig.utils.S3Adapter;
import models.Uin;
import models.Vid;
import pages.LoginOptionsPage;
import utils.BaseTestUtil;
import utils.BrowserStackLocalManager;
import utils.EsignetConfigManager;
import utils.EsignetUtil;
import utils.ExtentReportManager;
import utils.MockMdsManager;
import utils.ScreenshotUtil;
import utils.UINManager;
import utils.VIDManager;

public class BaseTest extends AdminTestUtil {

	private static final Logger LOGGER = LoggerFactory.getLogger(BaseTest.class);

	private static final ThreadLocal<WebDriver> driverThreadLocal = new ThreadLocal<>();
	private static final ThreadLocal<JavascriptExecutor> jseThreadLocal = new ThreadLocal<>();
	private static final ThreadLocal<Uin> threadUin = new ThreadLocal<>();
	private static final ThreadLocal<Vid> threadVid = new ThreadLocal<>();
	private static final ThreadLocal<Boolean> isKnownIssueScenario = new ThreadLocal<>();
	public static final ThreadLocal<Boolean> isMobileMode = new ThreadLocal<>();
	private static final ThreadLocal<String> mobileDeviceName = new ThreadLocal<>();

	public static int passedCount = 0;
	public static int failedCount = 0;
	public static int totalCount = 0;
	public static int knownIssueCount = 0;

	@BeforeAll
	public static void beforeAll() {
		boolean runOnBrowserStack = Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"));

		if (runOnBrowserStack) {
			try {
				BrowserStackLocalManager.start();
				LOGGER.info("BrowserStack Local (WireGuard) started");
			} catch (Exception e) {
				throw new RuntimeException("Failed to start BrowserStack Local", e);
			}
		}
	}

	private static final String PAR_TAG = "@PAR";

	private static final String AUTHORIZE_SCOPE_ONLY_TAG = "@AuthorizeScopeOnly";

	private static final Map<String, String[]> CLIENT_CONFIG_MAP = new HashMap<>();

	static {
		CLIENT_CONFIG_MAP.put("@PurposeLogin",
				new String[] { "$ID:CreateOIDCClient_with_purpose_type_login_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_PURPOSE_LOGIN$" });

		CLIENT_CONFIG_MAP.put("@PurposeLink",
				new String[] { "$ID:CreateOIDCClient_with_purpose_type_link_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_PURPOSE_LINK$" });

		CLIENT_CONFIG_MAP.put("@PurposeVerify",
				new String[] { "$ID:CreateOIDCClient_with_purpose_type_verify_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_PURPOSE_VERIFY$" });

		CLIENT_CONFIG_MAP.put("@PurposeNone",
				new String[] { "$ID:CreateOIDCClient_with_purpose_type_none_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_PURPOSE_NONE$" });

		CLIENT_CONFIG_MAP.put("@NoPurpose", new String[] { "$ID:CreateOIDCClient_with_no_purpose_Smoke_sid_clientId$",
				"$CLIENT_ASSERTION_PAR_JWT_NO_PURPOSE$" });

		CLIENT_CONFIG_MAP.put("@NoTitleAndSubTitle",
				new String[] { "$ID:CreateOIDCClient_with_purpose_title_and_subtitle_null_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_NO_TITLE$" });

		CLIENT_CONFIG_MAP.put("@EmptyTitleAndSubTitle",
				new String[] { "$ID:CreateOIDCClient_with_purpose_title_and_subtitle_empty_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_EMPTY_TITLE$" });

		CLIENT_CONFIG_MAP.put("@SingleAuthFactor",
				new String[] { "$ID:CreateOIDCClient_with_single_auth_factor_Smoke_sid_clientId$",
						"$CLIENT_ASSERTION_PAR_JWT_SINGLE_ACR_VALUE$" });

		CLIENT_CONFIG_MAP.put(PAR_TAG, new String[] { "$ID:CreateOIDCClient_par_required_Smoke_sid_clientId$",
				"$CLIENT_ASSERTION_PAR_JWT_PAR_REQUIRED$" });
	}

	@Before(order = 0)
	public void createExtentTestForScenario(Scenario scenario) {
		pages.ConsentPage.refreshAfterAttentionProceed = false;
		utils.ClaimsUtil.clearCachedRenderedAuthFactors();
		String browser = BaseTestUtil.getBrowserForScenario(scenario);
		String lang = BaseTestUtil.getThreadLocalLanguage();
		String testName = scenario.getName() + " [" + browser + " | " + lang + "]";
		String bugId = runners.Runner.getKnownIssueBugId(scenario.getName());
		if (bugId != null) {
			String displayId = runners.Runner.formatBugDisplayId(bugId);
			testName += " | Known Issue " + displayId;
			ExtentReportManager.createTest(testName, "Known Issues", displayId);
		} else {
			ExtentReportManager.createTest(testName);
		}
		ExtentReportManager
				.logStep("Scenario Started: " + scenario.getName() + " | Browser: " + browser + " | Language: " + lang);
	}

	@Before(order = 2)
	public void beforeAll(Scenario scenario) {
		if (isMobileMode.get() == null) {
			isMobileMode.set(false);
		}

		LOGGER.info("Initializing WebDriver...");

		String knownIssueBugId = runners.Runner.getKnownIssueBugId(scenario.getName());
		if (knownIssueBugId != null) {
			String displayId = runners.Runner.formatBugDisplayId(knownIssueBugId);
			String bugUrl = runners.Runner.getKnownIssueUrl(knownIssueBugId);
			LOGGER.info("Skipping Known Issue Scenario: " + scenario.getName() + " | Bug: " + displayId);
			isKnownIssueScenario.set(true);
			skipKnownIssue(scenario.getName(), displayId, bugUrl);
		}
		isKnownIssueScenario.set(false);

		String pluginName = EsignetUtil.getPluginName();

		if (scenario.getSourceTagNames().contains("@kbi")
				&& (!EsignetUtil.isKbiSupportedPlugin() || !EsignetUtil.isKbiOnlyLogin())) {
			skipWithReason("KBI feature scenarios apply only on KBI-only (Sunbird) login, not plugin '"
					+ pluginName + "'");
		}

		if (EsignetUtil.isKbiOnlyLogin()) {
			skipInapplicableKbiOnlyScenario(scenario);
		}

		totalCount++;

		try {
			String scenarioBrowser = BaseTestUtil.getBrowserForScenario(scenario);
			boolean browserTagPresent = BaseTestUtil.isBrowserTagPresent(scenario);
			boolean runOnBrowserStack = Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"));
			boolean runMultipleBrowsers = Boolean.parseBoolean(EsignetConfigManager.getproperty("runMultipleBrowsers"));

			WebDriver driver;

			if (runOnBrowserStack) {
				driver = setupBrowserStackDriver(scenario, runMultipleBrowsers, browserTagPresent, scenarioBrowser);
			} else {
				driver = setupLocalDriver(scenario, runMultipleBrowsers, browserTagPresent, scenarioBrowser);
			}

			driverThreadLocal.set(driver);
			jseThreadLocal.set((JavascriptExecutor) driver);
			BaseTestUtil.applyLocaleOverrideViaCdp(driver);

			if (Boolean.parseBoolean(EsignetConfigManager.getproperty("headless"))) {
				driver.manage().window().setSize(new Dimension(1920, 1080));
			} else {
				driver.manage().window().maximize();
			}
			driver.manage().timeouts().pageLoadTimeout(Duration.ofSeconds(30));

			String baseUrl = EsignetConfigManager.getproperty("eSignetbaseurl");
			String template = EsignetConfigManager.getproperty("authorizeUrlTemplate");

			if (AdminTestUtil.currentTestCaseName == null) {
				AdminTestUtil.currentTestCaseName = scenario.getName();
			}

			String clientIdKey = "$ID:CreateOIDCClient_all_Valid_Smoke_sid_clientId$";
			String clientAssertion = "$CLIENT_ASSERTION_PAR_JWT$";
			boolean isParScenario = scenario.getSourceTagNames().contains(PAR_TAG);
			boolean isAuthorizeScopeOnly = scenario.getSourceTagNames().contains(AUTHORIZE_SCOPE_ONLY_TAG);

			for (String tag : scenario.getSourceTagNames()) {
				if (CLIENT_CONFIG_MAP.containsKey(tag)) {
					String[] values = CLIENT_CONFIG_MAP.get(tag);
					clientIdKey = values[0];
					clientAssertion = values[1];
					break;
				}
			}

			if (isParScenario && !EsignetUtil.isParSupported()) {
				skipWithReason("Skipped: PAR is not supported in this environment");
			}

			boolean isKbiScenario = scenario.getSourceTagNames().contains("@kbi");
			boolean isSingleAuthFactor = scenario.getSourceTagNames().contains("@SingleAuthFactor");
			String clientId = EsignetUtil.resolveClientId(clientIdKey);

			String acrValues;
			if (EsignetUtil.isKbiOnlyLogin()) {
				acrValues = EsignetUtil.KBI_ACR_VALUE;
			} else if (isKbiScenario) {
				acrValues = EsignetUtil.DEFAULT_ACR_VALUES + " " + EsignetUtil.KBI_ACR_VALUE;
			} else if (isSingleAuthFactor && EsignetUtil.isPreconfiguredPrimaryOidcClient(clientId)) {
				acrValues = EsignetUtil.SINGLE_AUTH_FACTOR_ACR_VALUE;
			} else {
				acrValues = EsignetUtil.DEFAULT_ACR_VALUES;
			}

			String lang = BaseTestUtil.getThreadLocalLanguage();
			String iso = lang != null ? utils.LanguageUtil.getIsoLanguageCode(lang) : null;
			String uiLocales = iso != null ? iso : "en";

			String authorizeUrl;
			if (isParScenario || EsignetUtil.isParRequired()) {
				String requestUri = EsignetUtil.generateParRequestUri(clientIdKey, clientAssertion, acrValues, uiLocales);
				String updatedTemplate = template.replace("$REQUEST_URI$", requestUri).replace("$CLIENT_ID$", clientId);
				authorizeUrl = baseUrl + updatedTemplate;
			} else {
				if (isAuthorizeScopeOnly) {
					authorizeUrl = EsignetUtil.generateDirectAuthorizeUrlWithoutClaims(clientId,
							EsignetUtil.AUTHORIZE_SCOPE_ONLY);
				} else if (isSingleAuthFactor) {

					authorizeUrl = EsignetUtil.generateDirectAuthorizeUrlWithPkce(clientId, acrValues, uiLocales);
				} else {
					authorizeUrl = EsignetUtil.generateDirectAuthorizeUrl(clientId, acrValues, uiLocales);
				}
			}

			BasePage.authorizeUrl = authorizeUrl;
			BasePage.authorizeClientIdKey = clientIdKey;
			BasePage.authorizeClientAssertion = clientAssertion;
			BasePage.authorizeScopeOnlyScenario = isAuthorizeScopeOnly;
			BasePage.authorizeAcrValues = acrValues;
			BasePage.authorizeUiLocales = uiLocales;
			BasePage.authorizeRequiresPkce = isSingleAuthFactor || isAuthorizeScopeOnly;
			BasePage.parScenario = isParScenario || EsignetUtil.isParRequired();
			BasePage.authorizeUrlTampered = false;
			LOGGER.info("Authorize URL: " + authorizeUrl);

			JavascriptExecutor jse = (JavascriptExecutor) driver;
			driver.get(baseUrl);
			driver.manage().deleteAllCookies();
			jse.executeScript("window.localStorage.clear(); window.sessionStorage.clear();");

			driver.get(authorizeUrl);

			String landedUrl = driver.getCurrentUrl();
			if (isAuthorizeInvalidClientLanding(landedUrl)) {
				throw new IllegalStateException(
						"Authorize URL was rejected with invalid_client. The provisioned client is misconfigured; "
								+ "falling back to the relying party would hide that failure. Landed: "
								+ maskSensitiveUrlParams(landedUrl));
			}
			if (isAuthorizeInvalidRequestLanding(landedUrl)) {
				if (isAuthorizeScopeOnly) {
					throw new IllegalStateException(
							"Authorize-scope-only URL was rejected with invalid_request. Falling back to the "
									+ "relying party's Sign in with eSignet button would drop scope=Manage-VID and "
									+ "re-add claims, which is exactly what this scenario must not do. Landed: "
									+ maskSensitiveUrlParams(landedUrl));
				}
				if (isSingleAuthFactor) {
					throw new IllegalStateException(
							"Single-auth-factor URL was rejected with invalid_request. Falling back to the "
									+ "relying party's Sign in with eSignet button would replace the single ACR with "
									+ "the RP's default multi-factor request. Landed: "
									+ maskSensitiveUrlParams(landedUrl));
				}
				LOGGER.warn("Authorize URL redirected to invalid_request ({}) - retrying via 'Sign In with eSignet' "
						+ "on the relying party", maskSensitiveUrlParams(landedUrl));
				String savedAuthorizeUrl = BasePage.authorizeUrl;
				BasePage.authorizeUrl = null;
				try {
					new BasePage(driver).clickSignInWithEsignetOnRelyingPartyPortal();
				} finally {
					BasePage.authorizeUrl = savedAuthorizeUrl != null ? savedAuthorizeUrl : driver.getCurrentUrl();
				}
			}

			BasePage.markAuthorizeSessionFresh();
			String effectiveUrl = driver.getCurrentUrl();
			LOGGER.info("Navigated to URL: " + maskSensitiveUrlParams(effectiveUrl));
			utils.ClaimsUtil.parseFromUrl(effectiveUrl);

			if (!isAuthorizeScopeOnly) {
				String currentLanguage = System.getProperty("currentRunLanguage", "eng");
				try {
					new LoginOptionsPage(driver).selectLanguageByCode(currentLanguage);
				} catch (Exception e) {

					LOGGER.warn("UI language switch to '{}' skipped/failed (continuing): {}",
							currentLanguage, e.getMessage());
				}
			}

		} catch (SkipException e) {

			throw e;
		} catch (Exception e) {
			String detail = describeException(e);
			LOGGER.error("Failed to initialize WebDriver: " + detail);
			ExtentReportManager.getTest().fail("❌ WebDriver setup failed: " + detail);
			ExtentReportManager.flushReport();
			throw new RuntimeException(e);
		}
	}

	@Before("@NeedsUIN")
	public void handleUIN(Scenario scenario) throws InterruptedException {
		Uin uinDetails = UINManager.acquireUIN();
		threadUin.set(uinDetails);
	}

	@Before("@NeedsVID")
	public void handleVID(Scenario scenario) throws InterruptedException {
		if (!VIDManager.hasAvailableVid()) {
			skipWithReason("No VID available - enable CreateVID prerequisite or set vid in config.properties");
		}
		Vid vidDetails = VIDManager.acquireVID();
		threadVid.set(vidDetails);
	}

	@Before(order = 20, value = "@BiometricLogin")
	public void startMockMdsForBiometricLogin(Scenario scenario) throws Exception {
		if (Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"))) {
			skipWithReason("Mock MDS requires local browser (localhost SBI ports)");
		}
		MockMdsManager.ensureDevicePartnerP12Available();
		MockMdsManager.startForBiometricScan();
		if (!MockMdsManager.verifyDeviceDiscoveryOnLocalhost()) {
			skipWithReason("Mock MDS localhost L1/Auth/Ready probe failed");
		}
	}

	@Before("@BiometricDeviceNotDetected or @BiometricDeviceDetectedOnRetry or @BiometricAuthenticationFlow")
	public void ensureMockMdsStoppedBeforeDeviceNotFoundScan(Scenario scenario) {
		if (Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"))) {
			return;
		}
		MockMdsManager.stopAll();
	}

	@Before("@RequiresMockMds")
	public void startMockMds(Scenario scenario) throws Exception {
		if (Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"))) {
			skipWithReason("Mock MDS requires a local browser that can reach localhost SBI ports");
		}
		MockMdsManager.startForAuth();
	}

	@After("@RequiresMockMds or @BiometricDeviceNotDetected or @BiometricDeviceDetectedOnRetry or @BiometricLogin or @BiometricAuthenticationFlow")
	public void stopMockMds(Scenario scenario) {
		MockMdsManager.stopAll();
	}

	@BeforeStep
	public void beforeStep(Scenario scenario) {
		String stepName = getStepName(scenario);
		ExtentCucumberAdapter.getCurrentStep().log(Status.INFO, "➡️ Step Started: " + stepName);
	}

	@After
	public void clearUinVid() {
		threadUin.remove();
		threadVid.remove();
	}

	@After
	public void afterScenario(Scenario scenario) {
		WebDriver driver = driverThreadLocal.get();

		String publicUrl = null;
		String videoUrl = null;

		boolean runOnBrowserStack = Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"));

		if (runOnBrowserStack && driver instanceof RemoteWebDriver) {
			RemoteWebDriver remoteDriver = (RemoteWebDriver) driver;
			String sessionId = remoteDriver.getSessionId().toString();

			try {
				String jsonUrl = "https://api.browserstack.com/automate/sessions/" + sessionId + ".json";
				String username = EsignetConfigManager.getproperty("browserstack_username");
				String accessKey = EsignetConfigManager.getproperty("browserstack_access_key");
				String auth = username + ":" + accessKey;
				String basicAuth = "Basic " + Base64.getEncoder().encodeToString(auth.getBytes());

				HttpURLConnection conn = (HttpURLConnection) new URL(jsonUrl).openConnection();
				conn.setRequestMethod("GET");
				conn.setRequestProperty("Authorization", basicAuth);
				conn.setConnectTimeout(10000);
				conn.setReadTimeout(10000);

				if (conn.getResponseCode() == 200) {
					StringBuilder response = new StringBuilder();
					try (BufferedReader in = new BufferedReader(new InputStreamReader(conn.getInputStream()))) {
						String inputLine;
						while ((inputLine = in.readLine()) != null)
							response.append(inputLine);
					}

					JSONObject jsonResponse = new JSONObject(response.toString());
					JSONObject session = jsonResponse.getJSONObject("automation_session");

					publicUrl = session.getString("public_url");
					videoUrl = session.getString("video_url");

					if (publicUrl != null) {
						ExtentReportManager.getTest()
								.info("<a href='" + publicUrl + "' target='_blank'>View on BrowserStack</a>");
					}
					if (videoUrl != null) {
						ExtentReportManager.getTest()
								.info("<a href='" + videoUrl + "' target='_blank'>Click here to view only Video</a>");
					}
					BrowserStackLocalManager.stop();

				} else {
					ExtentReportManager.getTest().warning(
							"Failed to fetch BrowserStack session JSON, response code: " + conn.getResponseCode());
				}

			} catch (Exception e) {
				ExtentReportManager.getTest()
						.warning("Failed to fetch BrowserStack build/session info:" + e.getMessage());
			}
		}

		try {
			if (scenario.isFailed()) {

				failedCount++;
				ExtentReportManager.incrementFailed();
				attachScenarioScreenshot(driver, scenario);
				ExtentReportManager.getTest().fail("❌ Scenario Failed: " + scenario.getName());

			} else if (scenario.getStatus().toString().equalsIgnoreCase("SKIPPED")
					&& runners.Runner.isKnownIssue(scenario.getName())) {

				String bugId = runners.Runner.getKnownIssueBugId(scenario.getName());
				String displayId = runners.Runner.formatBugDisplayId(bugId);
				String bugUrl = runners.Runner.getKnownIssueUrl(bugId);

				ExtentReportManager.incrementKnownIssue();
				if (driver != null) {
					attachScenarioScreenshot(driver, scenario);
				}
				ExtentReportManager.getTest().skip("🟠 Known Issue " + displayId
						+ " → <a href='" + bugUrl + "' target='_blank'>" + bugUrl + "</a>");

			} else if (scenario.getStatus().toString().equalsIgnoreCase("SKIPPED")) {

				ExtentReportManager.incrementSkipped();
				attachScenarioScreenshot(driver, scenario);
				ExtentReportManager.getTest().skip("⚠️ Scenario Skipped: " + scenario.getName());

			} else {
				passedCount++;
				ExtentReportManager.incrementPassed();
				ExtentReportManager.getTest().pass("✅ Scenario Passed: " + scenario.getName());
			}

			ExtentReportManager.flushReport();
		} finally {

			if (driver != null) {
				try {
					LOGGER.info("Closing WebDriver session...");
					driver.quit();
				} catch (Exception e) {
					LOGGER.warn("Error while closing WebDriver: " + e.getMessage());
				} finally {
					driverThreadLocal.remove();
					jseThreadLocal.remove();
				}
			}
		}
	}

	@AfterAll
	public static void afterAll() {
		boolean runOnBrowserStack = Boolean.parseBoolean(EsignetConfigManager.getproperty("runOnBrowserStack"));

		if (runOnBrowserStack) {
			try {
				BrowserStackLocalManager.stop();
				LOGGER.info("BrowserStack Local (WireGuard) stopped");
			} catch (Exception e) {
				LOGGER.error("Error stopping BrowserStack Local", e);
			}
		}
	}

	@Before(value = "@registrationProcess", order = 1)
	public void skipRegistrationIfSignupServiceNotDeployed(Scenario scenario) {
		if (!EsignetUtil.isSignupServiceDeployed()) {
			skipWithReason("Signup service is not deployed in this environment - skipping end-to-end registration flow");
		}
	}

	private void attachScenarioScreenshot(WebDriver driver, Scenario scenario) {
		if (driver == null) {
			ExtentReportManager.getTest().warning("Screenshot skipped because WebDriver was not initialized.");
			return;
		}
		try {
			String screenshotName = scenario.getName().replaceAll("[^a-zA-Z0-9]", "_");
			ScreenshotUtil.attachScreenshot(driver, screenshotName);
		} catch (Exception e) {
			ExtentReportManager.getTest().warning("Failed to capture screenshot: " + e.getMessage());
		}
	}

	private boolean isAuthorizeInvalidClientLanding(String landedUrl) {
		if (landedUrl == null || landedUrl.isBlank()) {
			return false;
		}
		String lower = landedUrl.toLowerCase();
		// OAuth client auth failure only — do not treat this as recoverable for any plugin.
		return containsQueryParam(lower, "error", "invalid_client")
				|| containsQueryParam(lower, "errorcode", "invalid_client");
	}

	private boolean isAuthorizeInvalidRequestLanding(String landedUrl) {
		if (landedUrl == null || landedUrl.isBlank()) {
			return false;
		}
		String lower = landedUrl.toLowerCase();
		// Malformed authorize URL only. Shared recovery path for mosipid/mock/sunbird.
		return containsQueryParam(lower, "error", "invalid_request")
				|| containsQueryParam(lower, "errorcode", "invalid_request")
				|| containsQueryParam(lower, "error", "invalid+client_id")
				|| containsQueryParam(lower, "errorcode", "invalid+client_id")
				|| containsQueryParam(lower, "error", "invalid_client_id")
				|| containsQueryParam(lower, "errorcode", "invalid_client_id");
	}

	private static boolean containsQueryParam(String lowerUrl, String name, String value) {
		int from = 0;
		String token = name + "=" + value;
		while ((from = lowerUrl.indexOf(token, from)) >= 0) {
			int end = from + token.length();
			if (end == lowerUrl.length() || "&#".indexOf(lowerUrl.charAt(end)) >= 0) {
				return true;
			}
			from = end;
		}
		return false;
	}

	private static String maskSensitiveUrlParams(String url) {
		if (url == null || url.isBlank()) {
			return url;
		}
		String masked = url.replaceAll(
				"(?i)([?&](?:code|access_token|id_token|refresh_token|client_secret|assertion)=)[^&#]*", "$1***");
		int hash = masked.indexOf('#');
		if (hash >= 0 && hash < masked.length() - 1) {
			masked = masked.substring(0, hash + 1) + "***";
		}
		return masked;
	}

	private void skipInapplicableKbiOnlyScenario(Scenario scenario) {
		String uri = scenario.getUri() == null ? "" : scenario.getUri().toString();
		Set<String> tags = new HashSet<>(scenario.getSourceTagNames());
		if (uri.contains("LoginWithInji") || uri.contains("VideoPreview") || uri.contains("SignUp")
				|| uri.contains("ConsentRegistry")) {
			skipWithReason("Not applicable on KBI-only login");
		}
		if (tags.contains("@PasswordLogin") || tags.contains("@BiometricLogin")
				|| tags.contains("@BiometricDeviceNotDetected") || tags.contains("@BiometricDeviceDetectedOnRetry")
				|| tags.contains("@BiometricAuthenticationFlow") || tags.contains("@NeedsUIN")
				|| tags.contains("@supportOfPrefixAndPostfix") || tags.contains("@PurposeLogin")
				|| tags.contains("@PurposeLink") || tags.contains("@PurposeVerify")
				|| tags.contains("@PurposeNone") || tags.contains("@NoPurpose")
				|| tags.contains("@NoTitleAndSubTitle") || tags.contains("@EmptyTitleAndSubTitle")
				|| tags.contains("@SingleAuthFactor") || tags.contains("@PAR")
				|| tags.contains("@AuthorizeScopeOnly") || tags.contains("@registrationProcess")
				|| tags.contains("@ConsentToUpdateProfile") || tags.contains("@mobile")) {
			skipWithReason("OTP/password/biometric/purpose-client flow is not offered on KBI-only login");
		}
	}

	private void skipWithReason(String reason) {
		ExtentReportManager.getTest().warning(reason);
		throw new SkipException(reason);
	}

	private void skipKnownIssue(String scenarioName, String displayId, String bugUrl) {
		ExtentReportManager.getTest().skip("🟠 Known Issue " + displayId
				+ " → <a href='" + bugUrl + "' target='_blank'>" + bugUrl + "</a>");
		throw new SkipException("Known Issue - Skipped: " + scenarioName + " | " + displayId);
	}

	@Before(value = "@mobile", order = 1)
	public void enableMobileMode(Scenario scenario) {
		String mobileDevice = EsignetConfigManager.getproperty("mobileDevice");
		if (mobileDevice == null || mobileDevice.isBlank()) {
			throw new IllegalStateException("mobileDevice property must be configured for `@mobile` scenarios");
		}
		isMobileMode.set(true);
		mobileDeviceName.set(mobileDevice);
		LOGGER.info("Mobile emulation enabled for scenario: " + scenario.getName() + " using device: " + mobileDevice);
	}

	@After("@mobile")
	public void disableMobileMode() {
		isMobileMode.remove();
		mobileDeviceName.remove();
		LOGGER.info("Mobile emulation disabled for next scenarios");
	}

	public static WebDriver getDriver() {
		return driverThreadLocal.get();
	}

	public static JavascriptExecutor getJse() {
		return jseThreadLocal.get();
	}

	private WebDriver setupBrowserStackDriver(Scenario scenario, boolean isMulti, boolean tagPresent, String browser)
			throws Exception {
		LOGGER.info("Running scenario on BrowserStack browser: " + browser);
		return BaseTestUtil.getWebDriverInstance(browser);
	}

	private WebDriver setupLocalDriver(Scenario scenario, boolean isMulti, boolean tagPresent, String browser)
			throws IOException {
		LOGGER.info("Running scenario on local browser" + (isMulti ? " (multi)" : "") + ": " + browser);
		return BaseTestUtil.getLocalWebDriverInstance(browser, Boolean.TRUE.equals(isMobileMode.get()),
				mobileDeviceName.get());
	}

	private String getStepName(Scenario scenario) {
		try {
			Field testCaseField = scenario.getClass().getDeclaredField("testCase");
			testCaseField.setAccessible(true);
			TestCase testCase = (TestCase) testCaseField.get(scenario);
			List<TestStep> testSteps = testCase.getTestSteps();

			for (TestStep step : testSteps) {
				if (step instanceof PickleStepTestStep) {
					return ((PickleStepTestStep) step).getStep().getText();
				}
			}
		} catch (Exception e) {
			return "Unknown Step";
		}
		return "Unknown Step";
	}

	public static void pushReportsToS3(String lang) {
		String timestamp = new SimpleDateFormat("yyyy-MM-dd_HH-mm").format(new Date());
		String variant = EsignetConfigManager.getproperty("pluginToExecute");
		if ("mosip".equalsIgnoreCase(variant)) {
			variant = "mosipid";
		}
		String newFileName = "mosip-" + getEnvName() + "-eSignetUI-" + variant + "-" + timestamp + "-report_T-"
				+ ExtentReportManager.getTotalCount() + "_P-" + ExtentReportManager.getPassedCount() + "_S-"
				+ ExtentReportManager.getSkippedCount() + "_F-" + ExtentReportManager.getFailedCount() + "_I-0_KI-"
				+ ExtentReportManager.getKnownIssueCount() + ".html";
		File originalReportFile = new File(System.getProperty("user.dir") + "/test-output/ExtentReport.html");
		File newReportFile = new File(System.getProperty("user.dir") + "/test-output/" + newFileName);

		if (originalReportFile.renameTo(newReportFile)) {
			LOGGER.info("Report renamed to: " + newFileName);
		} else {
			LOGGER.error("Failed to rename the report file.");
		}

		if (EsignetConfigManager.getPushReportsToS3().equalsIgnoreCase("yes")) {
			S3Adapter s3Adapter = new S3Adapter();
			boolean isStoreSuccess = false;
			try {
				isStoreSuccess = s3Adapter.putObject(EsignetConfigManager.getS3Account(), "", null, null, newFileName,
						newReportFile);
				LOGGER.info("isStoreSuccess:: " + isStoreSuccess);
			} catch (Exception e) {
				LOGGER.error("Error occurred while pushing the object: " + e.getLocalizedMessage());
				LOGGER.error(e.getMessage());
			}
		}
	}

	public static String getEnvName() {
		String baseUrl = EsignetConfigManager.getproperty("baseurl");
		String host = URI.create(baseUrl).getHost();
		String[] parts = host.split("\\.");

		LOGGER.info("--- ApplnURI ---" + BaseTestCase.ApplnURI);
		BaseTestCase.ApplnURI = System.getProperty("env.endpoint");

		String envName = "";
		if (parts.length >= 3) {
			envName = parts[1];
		}

		return envName;
	}

	public Uin getUinDetails() {
		return threadUin.get();
	}

	public String getUin() {
		return getUinDetails() != null ? getUinDetails().getUin() : null;
	}

	public Vid getVidDetails() {
		return threadVid.get();
	}

	public String getVid() {
		return getVidDetails() != null ? getVidDetails().getVid() : null;
	}

	private static String describeException(Throwable error) {
		StringBuilder detail = new StringBuilder();
		Throwable current = error;
		while (current != null) {
			if (detail.length() > 0) {
				detail.append(" | caused by: ");
			}
			detail.append(current.getClass().getSimpleName());
			if (current.getMessage() != null && !current.getMessage().isBlank()) {
				detail.append(": ").append(current.getMessage());
			}
			current = current.getCause();
		}
		return detail.toString();
	}

}
