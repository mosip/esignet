package stepdefinitions;

import org.apache.log4j.Logger;
import org.openqa.selenium.WebDriver;
import org.openqa.selenium.chromium.ChromiumDriver;
import org.testng.SkipException;

import base.BaseTest;
import io.cucumber.java.After;
import io.cucumber.java.Before;
import utils.EsignetConfigManager;
import utils.ExtentReportManager;

/**
 * Switches for the wallet login scenarios. This class has no constructor arguments on purpose: it runs
 * before the browser exists, so it must not build page objects.
 * <ul>
 * <li>{@code @walletLogin} scenarios run only when {@code walletLoginEnabled=true}, so builds without wallet
 * login are not turned red.</li>
 * <li>{@code @walletPending} scenarios also need {@code runPendingWalletScenarios=true}. They are written
 * from the QA test cases but have never run against a deployed build.</li>
 * <li>{@code @waitingForBackend} scenarios check something the UI is built to show but the backend does not send
 * yet. They document the gap and run only when {@code runKnownGapScenarios=true}.</li>
 * <li>{@code @needsBlockedUser} scenarios need a user the policy check refuses, given by
 * {@code walletBlockedIndividualId}; without it they are skipped.</li>
 * <li>{@code @needsTrustedIssuerCheck} scenarios send a credential from an issuer eSignet must refuse. That only
 * happens when the wallet's verifier row enforces trusted issuers, so they run only when
 * {@code walletTrustedIssuerEnforced=true}.</li>
 * <li>{@code @walletOffline} scenarios switch the browser offline; the network is restored afterwards even
 * when the scenario fails half way.</li>
 * </ul>
 */
public class WalletScenarioHooks {

	private static final Logger logger = Logger.getLogger(WalletScenarioHooks.class);

	@Before(value = "@walletLogin", order = 1)
	public void skipUnlessWalletLoginEnabled() {
		if (!isEnabled("walletLoginEnabled")) {
			skip("Wallet login scenarios are off: set walletLoginEnabled=true when the build under test has wallet login");
		}
	}

	@Before(value = "@walletPending", order = 1)
	public void skipPendingScenariosUnlessRequested() {
		if (!isEnabled("runPendingWalletScenarios")) {
			skip("Pending wallet scenario: set runPendingWalletScenarios=true to run scenarios that have not "
					+ "been run against a deployed build yet");
		}
	}

	@Before(value = "@waitingForBackend", order = 1)
	public void skipKnownGapScenariosUnlessRequested() {
		if (!isEnabled("runKnownGapScenarios")) {
			skip("The UI is built for this but the backend does not send what it needs yet (see the scenario's comment). "
					+ "Set runKnownGapScenarios=true to run it");
		}
	}

	@Before(value = "@needsBlockedUser", order = 1)
	public void skipUnlessABlockedUserIsConfigured() {
		if (EsignetConfigManager.getProperty("walletBlockedIndividualId", "").isBlank()) {
			skip("No user that the policy check blocks is configured: set walletBlockedIndividualId to run this scenario");
		}
	}

	@Before(value = "@needsTrustedIssuerCheck", order = 1)
	public void skipUnlessTrustedIssuersEnforced() {
		if (!isEnabled("walletTrustedIssuerEnforced")) {
			skip("The wallet's verifier row does not enforce trusted issuers: set walletTrustedIssuerEnforced=true "
					+ "(and register the issuer CA, see the README) to run this scenario");
		}
	}

	// A higher order runs earlier for After hooks, so this restores the network before the browser is closed.
	@After(value = "@walletOffline", order = 20000)
	public void restoreNetwork() {
		WebDriver driver = BaseTest.getDriver();
		if (driver instanceof ChromiumDriver) {
			try {
				((ChromiumDriver) driver).deleteNetworkConditions();
			} catch (RuntimeException e) {
				logger.warn("Could not restore the network after an offline scenario: " + e.getMessage());
			}
		}
	}

	private static boolean isEnabled(String key) {
		return Boolean.parseBoolean(EsignetConfigManager.getProperty(key, "false").trim());
	}

	private static void skip(String reason) {
		if (ExtentReportManager.getTest() != null) {
			ExtentReportManager.getTest().warning(reason);
		}
		throw new SkipException(reason);
	}
}
