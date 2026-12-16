package runners;

import java.io.BufferedReader;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Properties;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.logging.Level;
import java.util.logging.Logger;

import org.junit.runner.RunWith;
import org.testng.TestNG;
import org.testng.annotations.DataProvider;
import org.testng.annotations.Test;

import com.aventstack.extentreports.service.ExtentService;

import base.BaseTest;
import constants.ESignetConstants;
import io.cucumber.junit.Cucumber;
import io.cucumber.testng.AbstractTestNGCucumberTests;
import io.cucumber.testng.CucumberOptions;
import io.cucumber.testng.FeatureWrapper;
import io.cucumber.testng.PickleWrapper;
import io.mosip.testrig.apirig.dataprovider.BiometricDataProvider;
import io.mosip.testrig.apirig.testrunner.BaseTestCase;
import io.mosip.testrig.apirig.testrunner.ExtractResource;
import io.mosip.testrig.apirig.testrunner.OTPListener;
import io.mosip.testrig.apirig.utils.AdminTestUtil;
import io.mosip.testrig.apirig.utils.AuthTestsUtil;
import io.mosip.testrig.apirig.utils.CertsUtil;
import io.mosip.testrig.apirig.utils.JWKKeyUtil;
import io.mosip.testrig.apirig.utils.KeyCloakUserAndAPIKeyGeneration;
import io.mosip.testrig.apirig.utils.KeycloakUserManager;
import io.mosip.testrig.apirig.utils.MispPartnerAndLicenseKeyGeneration;
import io.mosip.testrig.apirig.utils.OutputValidationUtil;
import io.mosip.testrig.apirig.utils.PartnerRegistration;
import utils.BaseTestUtil;
import utils.EsignetConfigManager;
import utils.EsignetUtil;
import utils.ExtentReportManager;
import utils.LanguageUtil;
import utils.ScenarioResultListener;

@RunWith(Cucumber.class)
@CucumberOptions(
		features = {

				"classpath:featurefiles"
		},
		glue = {"stepdefinitions", "base"},
        monochrome = true,
        plugin = {"pretty",
                "html:reports",
                "html:target/cucumber.html", "json:target/cucumber.json",
                "summary", "com.aventstack.extentreports.cucumber.adapter.ExtentCucumberAdapter:"}

)
public class Runner extends AbstractTestNGCucumberTests {
	private static final Logger LOGGER = Logger.getLogger(BaseTestUtil.class.getName());
	private static String cachedPath = null;
	public static String jarUrl = Runner.class.getProtectionDomain().getCodeSource().getLocation().getPath();
	public static boolean skipAll = false;
	public static Map<String, String> knownIssues = new ConcurrentHashMap<>();
	private static final ScenarioResultListener RESULTS = new ScenarioResultListener(Runner.class);

	@Override
	@DataProvider(parallel = true, name = "scenarios")
	public Object[][] scenarios() {
		int threadCount = Integer.parseInt(EsignetConfigManager.getproperty("threadCount"));

		LOGGER.info("Executing DataProvider with thread count: " + threadCount);

		System.setProperty("dataproviderthreadcount", String.valueOf(threadCount));

		Object[][] base = filterByScenarioName(filterByFeatureFiles(super.scenarios()));
		boolean runMultipleBrowsers = Boolean.parseBoolean(EsignetConfigManager.getproperty("runMultipleBrowsers"));
		List<String> browsers = BaseTestUtil.getSupportedLocalBrowsers();

		String lang = System.getProperty("currentRunLanguage");

		if (runMultipleBrowsers && base.length > 0 && !browsers.isEmpty()) {
			List<Object[]> expanded = new ArrayList<>();
			for (Object[] scenario : base) {
				for (String browser : browsers) {
					expanded.add(new Object[] { scenario[0], scenario[1], browser, lang });
				}
			}
			return expanded.toArray(new Object[0][]);
		}

		List<Object[]> fallback = new ArrayList<>();
		for (Object[] scenario : base) {
			fallback.add(new Object[] { scenario[0], scenario[1], browsers.getFirst(), lang });
		}

		System.setProperty("testng.threadcount", String.valueOf(EsignetConfigManager.getproperty("threadCount")));

		return fallback.toArray(new Object[0][]);
	}

	private static void applyCucumberTagFilterFromConfig() {
		String existing = System.getProperty("cucumber.filter.tags");
		if (existing != null && !existing.trim().isEmpty()) {
			LOGGER.info("Using cucumber.filter.tags from system property: " + existing);
			return;
		}
		String tags = EsignetConfigManager.getproperty("cucumber.filter.tags");
		if (tags != null && !tags.trim().isEmpty()) {
			System.setProperty("cucumber.filter.tags", tags.trim());
			LOGGER.info("Using cucumber.filter.tags from config.properties: " + tags.trim());
		}
	}

	private static Object[][] filterByFeatureFiles(Object[][] scenarios) {
		String featureFilesToExecute = EsignetConfigManager.getproperty("featureFilesToExecute");
		if (featureFilesToExecute == null || featureFilesToExecute.trim().isEmpty()) {
			return scenarios;
		}

		Set<String> requestedFeatures = new HashSet<>();
		for (String name : featureFilesToExecute.split(",")) {
			if (!name.trim().isEmpty()) {
				requestedFeatures.add(name.trim().toLowerCase(Locale.ROOT));
			}
		}

		if (requestedFeatures.isEmpty()) {
			return scenarios;
		}

		List<Object[]> filtered = new ArrayList<>();
		for (Object[] scenario : scenarios) {
			PickleWrapper pickle = (PickleWrapper) scenario[0];
			String uri = pickle.getPickle().getUri().toString();
			String fileName = uri.substring(Math.max(uri.lastIndexOf('/'), uri.lastIndexOf('\\')) + 1);
			if (fileName.toLowerCase(Locale.ROOT).endsWith(".feature")) {
				fileName = fileName.substring(0, fileName.length() - ".feature".length());
			}
			if (requestedFeatures.contains(fileName.toLowerCase(Locale.ROOT))) {
				filtered.add(scenario);
			}
		}

		if (filtered.isEmpty()) {
			LOGGER.warning("featureFilesToExecute=" + requestedFeatures
					+ " matched no scenarios out of " + scenarios.length
					+ " - check for a typo/stale entry; running all scenarios instead of silently running none.");
			return scenarios;
		}

		LOGGER.info("featureFilesToExecute=" + requestedFeatures + " selected " + filtered.size() + "/"
				+ scenarios.length + " scenarios");

		return filtered.toArray(new Object[0][]);
	}

	private static Object[][] filterByScenarioName(Object[][] scenarios) {
		String raw = System.getProperty("runOnlyScenario");
		if (raw == null) {
			raw = EsignetConfigManager.getproperty("runOnlyScenario");
		}
		if (raw == null || raw.trim().isEmpty()) {
			return scenarios;
		}

		List<String> requestedNames = new ArrayList<>();
		for (String name : raw.split(",")) {
			if (!name.trim().isEmpty()) {
				requestedNames.add(name.trim().toLowerCase(Locale.ROOT));
			}
		}
		if (requestedNames.isEmpty()) {
			return scenarios;
		}

		List<Object[]> filtered = new ArrayList<>();
		for (Object[] scenario : scenarios) {
			PickleWrapper pickle = (PickleWrapper) scenario[0];
			String scenarioName = pickle.getPickle().getName().toLowerCase(Locale.ROOT);
			for (String requested : requestedNames) {
				if (scenarioName.contains(requested)) {
					filtered.add(scenario);
					break;
				}
			}
		}

		if (filtered.isEmpty()) {
			LOGGER.warning("runOnlyScenario=" + requestedNames
					+ " matched no scenarios out of " + scenarios.length
					+ " - check for a typo/stale entry; running all scenarios instead of silently running none.");
			return scenarios;
		}

		LOGGER.info("runOnlyScenario=" + requestedNames + " selected " + filtered.size() + "/"
				+ scenarios.length + " scenarios");

		return filtered.toArray(new Object[0][]);
	}

	@Test(dataProvider = "scenarios")
	public void runCustomScenario(PickleWrapper pickle, FeatureWrapper feature, String browser, String lang)
			throws Throwable {
		BaseTestUtil.setThreadLocalBrowser(browser);
		BaseTestUtil.setThreadLocalLanguage(lang);
		super.runScenario(pickle, feature);
	}

	@Override
	@Test(enabled = false)
	public void runScenario(PickleWrapper pickle, FeatureWrapper feature) {

	}

	public static void main(String[] args) {
		OTPListener otpListener = new OTPListener();
		boolean setupFailed = false;
		try {
			LOGGER.info("** ------------- Esignet UI Automation run started---------------------------- **");

			BaseTestCase.setRunContext(getRunType(), jarUrl);
			ExtractResource.removeOldMosipTestTestResource();
			if (getRunType().equalsIgnoreCase("JAR")) {
				ExtractResource.extractCommonResourceFromJar();
			} else {
				ExtractResource.copyCommonResources();
			}

			AdminTestUtil.init();
			EsignetConfigManager.init();
			applyCucumberTagFilterFromConfig();
			EsignetUtil.seedPreconfiguredIdsFromConfig();
			EsignetUtil.getPluginName();
			suiteSetup(getRunType());
			setLogLevels();
			otpListener.run();

			EsignetUtil.getSupportedLanguage();

			boolean runPrerequisiteSuite = Boolean
					.parseBoolean(EsignetConfigManager.getProperty("runPrerequisiteSuite", "true"));

			if (EsignetUtil.getPluginName().equals("mosipid")) {
				if (!runPrerequisiteSuite) {
					LOGGER.info("Skipping Keycloak/PMS provisioning because runPrerequisiteSuite=false");
				} else {
					try {
						KeycloakUserManager.removeUser();
						KeycloakUserManager.createUsers();
						KeycloakUserManager.closeKeycloakInstance();
						AdminTestUtil.getRequiredField();

						PartnerRegistration.deleteCertificates();
						AdminTestUtil.createAndPublishPolicy();
						AdminTestUtil.createEditAndPublishPolicy();
						try {
							PartnerRegistration.deviceGeneration();
						} catch (Exception e) {
							LOGGER.warning(
									"Device partner registration skipped (may already exist): " + e.getMessage());
						}
					} catch (Exception keycloakOrPmsSetupEx) {
						if (!EsignetUtil.canRunMosipidUiWithPreconfiguredIdentity()) {
							throw keycloakOrPmsSetupEx;
						}
						LOGGER.warning(
								"Keycloak/PMS setup failed; continuing with preconfigured uin/vid/phone from "
										+ "config.properties: " + keycloakOrPmsSetupEx.getMessage());
					}
				}
				utils.MockMdsManager.ensureDevicePartnerP12Available();

				try {
					BiometricDataProvider.generateBiometricTestData("Registration");
				} catch (Exception biometricSetupEx) {
					LOGGER.warning("Biometric test-data generation via embedded SBI skipped (Mock MDS handles UI "
							+ "biometrics for @BiometricLogin/@RequiresMockMds scenarios): " + biometricSetupEx.getMessage());
				}
				utils.MockMdsManager.stopAll();
			}

			List<String> languages = new ArrayList<>();
			String runLang = EsignetConfigManager.getproperty("runLanguage");

			if (runLang != null && !runLang.trim().isEmpty()) {
				LOGGER.info("Using runLanguage from config: " + runLang);

				String[] langs = runLang.split(",");
				for (String lang : langs) {
					if (!lang.trim().isEmpty()) {
						languages.add(lang.trim());
					}
				}
			} else {
				LOGGER.info("No runLanguage in config, loading from LanguageUtil");
				languages = LanguageUtil.supportedLanguages;
			}

			for (String lang : languages) {
				System.setProperty("currentRunLanguage", lang);
				resetCounters();
				ExtentReportManager.initReport(lang);

				LOGGER.info("=== Starting run for language: " + lang + " ===");
				startTestRunner();

				ExtentReportManager.flushReport();
				BaseTest.pushReportsToS3(lang);
			}
			updateFeaturesPath();

		} catch (Exception e) {
			LOGGER.severe("Exception " + e.getMessage());
			setupFailed = true;
		} finally {
			otpListener.bTerminate = true;
			try {
				boolean runPrerequisiteSuite = Boolean
						.parseBoolean(EsignetConfigManager.getProperty("runPrerequisiteSuite", "true"));
				if (runPrerequisiteSuite && EsignetUtil.getPluginName().equals("mosipid")) {
					KeycloakUserManager.removeUser();
				}
			} catch (Exception cleanupEx) {
				LOGGER.severe("Keycloak teardown failed: " + cleanupEx.getMessage());
			}
		}

		if (RESULTS.getSetupFailedCount() > 0) {
			LOGGER.warning(RESULTS.getSetupFailedCount() + " setup test(s) failed (client/identity provisioning); "
					+ "scenarios that need that data are skipped. This does not change the exit code.");
		}
		boolean successful = !setupFailed && RESULTS.isSuccessful();
		if (!successful) {
			LOGGER.severe("UI run failed: " + (setupFailed ? "the run stopped on an exception"
					: RESULTS.getFailedCount() > 0 ? RESULTS.getFailedCount() + " scenario(s) failed"
							: "no scenario was executed"));
		}
		System.exit(successful ? 0 : 1);
	}

	public static void suiteSetup(String runType) {
		BaseTestCase.initialize();
		LOGGER.info("Done with BeforeSuite and test case setup! su TEST EXECUTION!\n\n");

		if (!runType.equalsIgnoreCase("JAR")) {
			AuthTestsUtil.removeOldMosipTempTestResource();
		}

		BaseTestCase.currentModule = ESignetConstants.ESIGNETUI_MODULENAME + BaseTestCase.runContext;
		BaseTestCase.certsForModule = ESignetConstants.ESIGNETUI_MODULENAME + BaseTestCase.runContext;
		BaseTestCase.initializePMSDetails();
		AdminTestUtil.copymoduleSpecificAndConfigFile(ESignetConstants.ESIGNETUI_MODULENAME);
	}

	public static void startTestRunner() {
		File homeDir = resolveTestNgXmlFilesDirectory();
		LOGGER.info("TestNG suite directory: " + homeDir);

		boolean runPrerequisiteSuite = Boolean
				.parseBoolean(EsignetConfigManager.getProperty("runPrerequisiteSuite", "true"));

		List<File> suitesToRun = new ArrayList<>();
		if (runPrerequisiteSuite) {
			addSuiteFile(suitesToRun, homeDir, "mastertestsuite");
		} else {
			addSuiteFile(suitesToRun, homeDir, "esignetoidcclientv3suite");
			addSuiteFile(suitesToRun, homeDir, "testng.xml");
		}

		if (suitesToRun.isEmpty()) {
			LOGGER.severe("No TestNG suite files found in directory: " + homeDir);
			throw new IllegalStateException("No TestNG suite files found in directory: " + homeDir);
		}

		for (File file : suitesToRun) {
			runTestNgSuite(file);
		}
	}

	private static void addSuiteFile(List<File> suitesToRun, File homeDir, String nameFragment) {
		File[] files = homeDir.listFiles();
		if (files == null) {
			return;
		}
		for (File file : files) {
			if (file.getName().toLowerCase().contains(nameFragment)) {
				suitesToRun.add(file);
				return;
			}
		}
		LOGGER.warning("No TestNG suite matching '" + nameFragment + "' in " + homeDir);
	}

	private static void runTestNgSuite(File suiteFile) {
		TestNG runner = new TestNG();
		runner.addListener(RESULTS);
		List<String> suitefiles = new ArrayList<>();
		BaseTestCase.setReportName("esignet");
		suitefiles.add(suiteFile.getAbsolutePath());

		runner.setTestSuites(suitefiles);
		runner.setOutputDirectory("testng-report");
		System.getProperties().setProperty("testng.output.dir", "testng-report");

		LOGGER.info("Running suite: " + suiteFile.getName());

		try (InputStream input = Thread.currentThread().getContextClassLoader()
				.getResourceAsStream("extent.properties")) {
			Properties prop = new Properties();
			if (input != null) {
				prop.load(input);
				for (String name : prop.stringPropertyNames()) {
					System.setProperty(name, prop.getProperty(name));
				}
			} else {
				LOGGER.severe("extent.properties not found in classpath.");
			}
		} catch (IOException ex) {
			LOGGER.log(Level.SEVERE, "Error loading extent.properties", ex);
		}
		ExtentService.getInstance();

		runner.run();
	}

	public static String getRunType() {
		if (Runner.class.getResource("Runner.class").getPath().contains(".jar"))
			return "JAR";
		else
			return "IDE";
	}

	private static File resolveTestNgXmlFilesDirectory() {
		File cwd = new File(System.getProperty("user.dir"));
		if (getRunType().equalsIgnoreCase("JAR") && jarUrl != null) {
			File jarFile = new File(jarUrl);
			File[] candidates = {
					new File(jarFile.getParentFile().getParentFile(), "testNgXmlFiles"),
					new File(jarFile.getParentFile(), "testNgXmlFiles"),
					new File(cwd.getParentFile(), "testNgXmlFiles"),
					new File(cwd, "testNgXmlFiles")
			};
			for (File candidate : candidates) {
				if (candidate.isDirectory()) {
					return candidate;
				}
			}
		}
		File ideCandidate = new File(cwd, "testNgXmlFiles");
		if (ideCandidate.isDirectory()) {
			return ideCandidate;
		}
		File parentCandidate = new File(cwd.getParentFile(), "testNgXmlFiles");
		if (parentCandidate.isDirectory()) {
			return parentCandidate;
		}
		return ideCandidate;
	}

	public static void resetCounters() {
		BaseTest.totalCount = 0;
		BaseTest.passedCount = 0;
		BaseTest.failedCount = 0;
		BaseTest.knownIssueCount = 0;
	}

	public static String getGlobalResourcePath() {
		if (cachedPath != null) {
			return cachedPath;
		}

		String path = null;
		if (getRunType().equalsIgnoreCase("JAR")) {
			path = new File(jarUrl).getParentFile().getAbsolutePath() + "/MosipTestResource/MosipTemporaryTestResource";
		} else if (getRunType().equalsIgnoreCase("IDE")) {
			path = new File(Runner.class.getClassLoader().getResource("").getPath()).getAbsolutePath()
					+ "/MosipTestResource/MosipTemporaryTestResource";
			if (path.contains(ESignetConstants.TESTCLASSES))
				path = path.replace(ESignetConstants.TESTCLASSES, "classes");
		}

		if (path != null) {
			cachedPath = path;
			return path;
		} else {
			return "Global Resource File Path Not Found";
		}
	}

	public static String getResourcePath() {
		return getGlobalResourcePath();
	}

	private static void setLogLevels() {
		AdminTestUtil.setLogLevel();
		OutputValidationUtil.setLogLevel();
		PartnerRegistration.setLogLevel();
		KeyCloakUserAndAPIKeyGeneration.setLogLevel();
		MispPartnerAndLicenseKeyGeneration.setLogLevel();
		JWKKeyUtil.setLogLevel();
		CertsUtil.setLogLevel();
	}

	public static void updateFeaturesPath() {
		String os = System.getProperty("os.name").toLowerCase();
		String projectDir = System.getProperty("user.dir");
		if (os.contains("windows")) {
			System.setProperty("cucumber.features", projectDir + "\\src\\main\\resources\\featurefiles");
		} else {
			System.setProperty("cucumber.features", projectDir + "/src/main/resources/featurefiles");
		}
	}

	static {
		loadKnownIssues();
	}

	private static void loadKnownIssues() {
		InputStream knownIssuesStream = Runner.class.getClassLoader().getResourceAsStream("config/Known_Issues.txt");
		if (knownIssuesStream == null) {
			LOGGER.warning("Known issues file not found in classpath: config/Known_Issues.txt");
			return;
		}
		try (BufferedReader br = new BufferedReader(new InputStreamReader(knownIssuesStream, StandardCharsets.UTF_8))) {

			String line;
			while ((line = br.readLine()) != null) {

				line = line.trim();

				if (line.isEmpty() || line.startsWith("#") || !line.contains("------")) {
					continue;
				}

				String[] parts = line.split("------", 2);

				if (parts.length == 2) {
					String bugId = parts[0].trim();
					String scenarioName = normalizeScenarioName(parts[1]);
					if (scenarioName.regionMatches(true, 0, "Scenario:", 0, "Scenario:".length())) {
						scenarioName = normalizeScenarioName(scenarioName.substring("Scenario:".length()));
					}

					knownIssues.put(scenarioName, bugId);
				}
			}

			LOGGER.info("Known Issues Loaded: " + knownIssues);

		} catch (Exception e) {
			LOGGER.warning("Error reading Known_Issues.txt: " + e.getMessage());
		}
	}

	public static String getKnownIssueBugId(String scenarioName) {
		if (scenarioName == null) {
			return null;
		}
		return knownIssues.get(normalizeScenarioName(scenarioName));
	}

	public static boolean isKnownIssue(String scenarioName) {
		return getKnownIssueBugId(scenarioName) != null;
	}

	public static String formatBugDisplayId(String bugId) {
		if (bugId == null || bugId.isBlank()) {
			return "";
		}
		if (bugId.startsWith("http://") || bugId.startsWith("https://")) {
			int lastSlash = bugId.lastIndexOf('/');
			return lastSlash >= 0 && lastSlash < bugId.length() - 1 ? "#" + bugId.substring(lastSlash + 1) : bugId;
		}
		return bugId.matches("\\d+") ? "#" + bugId : bugId;
	}

	public static String getKnownIssueUrl(String bugId) {
		if (bugId == null || bugId.isBlank()) {
			return "";
		}
		if (bugId.startsWith("http://") || bugId.startsWith("https://")) {
			return bugId;
		}
		if (bugId.matches("\\d+")) {
			return "https://github.com/mosip/esignet/issues/" + bugId;
		}
		return "https://mosip.atlassian.net/browse/" + bugId;
	}

	private static String normalizeScenarioName(String name) {
		return name == null ? "" : name.trim().replaceAll("\\s+", " ");
	}
}
