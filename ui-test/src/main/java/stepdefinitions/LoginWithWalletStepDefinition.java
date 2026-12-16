package stepdefinitions;

import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ThreadLocalRandom;

import org.apache.log4j.Logger;
import org.openqa.selenium.WebDriver;
import org.testng.Assert;

import base.BasePage;
import base.BaseTest;
import io.cucumber.java.en.Then;
import io.cucumber.java.en.When;
import pages.ConsentPage;
import pages.LoginOptionsPage;
import pages.WalletLoginPage;
import utils.EsignetConfigManager;
import utils.EsignetUtil;
import utils.ExtentReportManager;
import utils.WalletSimulator;
import utils.WalletSimulator.PresentationOptions;
import utils.WalletSimulator.RequestObject;
import utils.WalletSimulator.SubmitResult;
import utils.WalletSimulator.WalletLink;
import utils.WalletUiParsers;

/**
 * Steps for login with a digital wallet (OpenID4VP). The browser steps drive the real eSignet UI; the wallet
 * steps play the phone: {@link WalletSimulator} runs the full exchange (fetch the request, present a signed
 * credential, exchange the response code for the user code).
 * The start of the flow ("user captures the authorize url") and its end (consent, redirect to the relying
 * party) reuse the existing steps.
 *
 * All wallet steps live in this one class on purpose: Cucumber creates one instance per scenario, which is
 * how the steps share the wallet, the request and the user code. Scenarios are switched on by
 * {@link WalletScenarioHooks}; the test case numbers in the feature tags (for example
 * {@code @TC_GH-2563_UI_16}) are the QA sheet's.
 */
public class LoginWithWalletStepDefinition {

	private static final Logger logger = Logger.getLogger(LoginWithWalletStepDefinition.class);

	/** The ACR that turns the wallet login on for a request. */
	private static final String WALLET_ACR = "mosip:idp:acr:linked-wallet";

	private final WebDriver driver;
	private final LoginOptionsPage loginOptionsPage;
	private final WalletLoginPage walletLoginPage;

	/** False when this browser cannot do what a step needs (for example no offline control on a remote driver). */
	private boolean walletApplicable = true;

	private WalletLink walletLink;
	private WalletSimulator wallet;
	private RequestObject requestObject;
	private SubmitResult submitResult;
	private String responseCode;
	/** Where the phone browser goes after the wallet answered: the page that shows the user code. */
	private String codePageLink;
	private String userCode;
	/** When the user code was issued: its lifetime starts here, whatever the page shows. */
	private long userCodeIssuedAtMillis;

	/** Number of flow/execute responses seen before the wallet opened the request. */
	private int flowCallsBeforeRequestOpened;
	private int wrongCodesTyped;
	private int attemptsBeforeShortCode = -1;
	private long waitBudgetSeconds = 45;
	private boolean secondWalletRejected;
	private String desktopTab;

	public LoginWithWalletStepDefinition(BaseTest baseTest) {
		this.driver = baseTest.getDriver();
		this.loginOptionsPage = new LoginOptionsPage(driver);
		this.walletLoginPage = new WalletLoginPage(driver);
	}

	// ------------------------------------------------ login page and QR wait view

	@When("user opens login with wallet via more ways to sign in if needed")
	public void userOpensLoginWithWalletViaMoreWaysToSignInIfNeeded() {
		if (walletLoginPage.waitForQrComponent(Duration.ofSeconds(3))) {
			ExtentReportManager.logStep("The QR view is already open: the wallet is the only login option");
			return;
		}
		loginOptionsPage.openLoginWithInjiViaMoreWaysToSignInIfNeeded();
	}

	@Then("verify the login with wallet option is displayed")
	public void verifyTheLoginWithWalletOptionIsDisplayed() {
		Assert.assertTrue(loginOptionsPage.isLoginWithInjiOptionVisible(),
				"The login with wallet option is not displayed on the login page");
	}

	@When("user clicks on login with wallet")
	public void userClicksOnLoginWithWallet() {
		// The wallet link arrives in flow responses, so start recording before the QR view appears.
		WalletSimulator.installFlowCapture(driver);
		walletLoginPage.waitForWalletEntryPoint(Duration.ofSeconds(30));
		if (walletLoginPage.isQrComponentPresent()) {
			ExtentReportManager.logStep("The QR view is already open: no wallet option to click");
			return;
		}
		Assert.assertTrue(loginOptionsPage.isLoginWithInjiOptionVisible(),
				"The login with wallet option is not displayed. If this build has no wallet login, set "
						+ "walletLoginEnabled=false so wallet scenarios are skipped.");
		loginOptionsPage.clickOnLoginWithInji();
	}

	@Then("verify wallet qr code and expiry countdown are displayed")
	public void verifyWalletQrCodeAndExpiryCountdownAreDisplayed() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForQrScreen("waiting", Duration.ofSeconds(30)),
				"The wallet QR view did not reach the 'waiting' screen (it shows: "
						+ walletLoginPage.currentQrScreen() + ")");
		Assert.assertTrue(walletLoginPage.isQrCodeDisplayed(), "Wallet QR code is not displayed");
		Assert.assertTrue(walletLoginPage.isQrCountdownDisplayed(), "QR expiry countdown is not displayed");
	}

	@Then("verify the wallet qr countdown decreases while waiting")
	public void verifyTheWalletQrCountdownDecreasesWhileWaiting() {
		int before = walletLoginPage.readCountdownSeconds();
		Assert.assertTrue(before > 0, "The QR countdown could not be read as a number of seconds");
		pause(3);
		int after = walletLoginPage.readCountdownSeconds();
		Assert.assertTrue(after >= 0 && after < before,
				"The QR countdown did not go down: " + before + "s then " + after + "s three seconds later");
	}

	@Then("verify there is no refresh option next to the wallet qr code")
	public void verifyThereIsNoRefreshOptionNextToTheWalletQrCode() {
		Assert.assertFalse(walletLoginPage.isRefreshOptionDisplayed(),
				"A Refresh or Retry option is shown next to the waiting QR code");
	}

	@Then("verify the wallet qr screen is {string}")
	public void verifyTheWalletQrScreenIs(String screen) {
		if (!walletApplicable) {
			return;
		}
		Duration timeout = Duration.ofSeconds(Math.max(30, waitBudgetSeconds));
		Assert.assertTrue(walletLoginPage.waitForQrScreen(screen, timeout),
				"The wallet QR view did not show the '" + screen + "' screen within " + timeout.toSeconds()
						+ "s (it shows: " + walletLoginPage.currentQrScreen() + ")");
	}

	@When("user waits {int} seconds on the wallet screen")
	public void userWaitsSecondsOnTheWalletScreen(int seconds) {
		pause(seconds);
	}

	@Then("verify the desktop checked the wallet status every 2 to 3 seconds")
	public void verifyTheDesktopCheckedTheWalletStatusEvery2To3Seconds() {
		List<Long> all = WalletSimulator.flowCallTimestamps(driver);
		List<Long> sinceRequestOpened = all.subList(Math.min(flowCallsBeforeRequestOpened, all.size()), all.size());
		Assert.assertTrue(sinceRequestOpened.size() >= 4,
				"Too few flow/execute calls to measure the polling rate: " + sinceRequestOpened.size());
		long median = WalletUiParsers.medianMillis(WalletUiParsers.gapsMillis(sinceRequestOpened));
		long min = Long.parseLong(EsignetConfigManager.getProperty("walletPollMinMillis", "1500"));
		long max = Long.parseLong(EsignetConfigManager.getProperty("walletPollMaxMillis", "3500"));
		ExtentReportManager.logStep("Median gap between status checks: " + median + " ms (allowed " + min + " to "
				+ max + " ms)");
		Assert.assertTrue(median >= min && median <= max,
				"The desktop checked the status every " + median + " ms, expected between " + min + " and " + max);
	}

	@When("user does not scan and waits for the qr countdown to end")
	public void userDoesNotScanAndWaitsForTheQrCountdownToEnd() {
		int seconds = walletLoginPage.readCountdownSeconds();
		if (seconds <= 0) {
			seconds = Integer.parseInt(EsignetConfigManager.getProperty("walletQrExpirySeconds", "180"));
		}
		waitBudgetSeconds = seconds + 30L;
		ExtentReportManager.logStep("Waiting up to " + waitBudgetSeconds + "s for the QR countdown to end");
	}

	@When("user opens the login again without the wallet ACR")
	public void userOpensTheLoginAgainWithoutTheWalletAcr() {
		String authorizeUrl = BasePage.authorizeUrl;
		Assert.assertNotNull(authorizeUrl, "No authorize URL was captured for this scenario");
		String withoutWallet = WalletUiParsers.withoutAcrValue(authorizeUrl, WALLET_ACR);
		Assert.assertNotEquals(withoutWallet, authorizeUrl,
				"The authorize URL does not request the wallet ACR (" + WALLET_ACR + "), so there is nothing to leave out");
		driver.get(withoutWallet);
		ExtentReportManager.logStep("Opened the login with an ACR list that leaves out " + WALLET_ACR);
	}

	@Then("verify the login page shows no wallet option")
	public void verifyTheLoginPageShowsNoWalletOption() {
		Assert.assertTrue(walletLoginPage.isWalletOptionAbsent(Duration.ofSeconds(30)),
				"A wallet option is shown although the request does not ask for the wallet ACR");
	}

	@Then("verify the wallet request ends without a login once its time is up")
	public void verifyTheWalletRequestEndsWithoutALoginOnceItsTimeIsUp() {
		if (!walletApplicable) {
			return;
		}
		// The request lives as long as the backend's state TTL (about 5 minutes); the QR countdown is not a guide
		// here because it stops applying once the wallet has opened the request.
		long budget = Long.parseLong(EsignetConfigManager.getProperty("walletQrExpirySeconds", "300")) + 120L;
		ExtentReportManager.logStep("Waiting up to " + budget + "s for an opened, never answered request to end");
		Assert.assertTrue(walletLoginPage.waitForRequestToEnd(Duration.ofSeconds(budget)),
				"The wait never ended within " + budget + "s: the desktop still shows screen '"
						+ walletLoginPage.currentQrScreen() + "' for a request the wallet opened and never answered");
	}

	@When("user clicks retry on the wallet qr screen")
	public void userClicksRetryOnTheWalletQrScreen() {
		if (!walletApplicable) {
			return;
		}
		// A retry makes a new request, so the old wallet link no longer applies. The browser keeps every flow response
		// it recorded, and the next wallet step would pick the old link from them: start the recording again first.
		WalletSimulator.installFlowCapture(driver);
		walletLoginPage.clickRetry();
		walletLink = null;
	}

	@When("user goes offline on the desktop for {int} seconds")
	public void userGoesOfflineOnTheDesktopForSeconds(int seconds) {
		if (!walletLoginPage.isNetworkControlSupported()) {
			walletApplicable = false;
			ExtentReportManager.notApplicable("Network conditions can't be controlled on this driver (for example "
					+ "BrowserStack): offline simulation not supported");
			return;
		}
		walletLoginPage.setOffline(true);
		ExtentReportManager.logStep("Simulated network loss on the desktop (browser offline)");
		pause(seconds);
	}

	@When("user goes back online on the desktop")
	public void userGoesBackOnlineOnTheDesktop() {
		if (!walletApplicable) {
			return;
		}
		walletLoginPage.setOffline(false);
		ExtentReportManager.logStep("Restored the network (browser online)");
	}

	// ----------------------------------------------------- wallet (phone) side

	@When("wallet opens the request from the qr code")
	public void walletOpensTheRequestFromTheQrCode() throws Exception {
		if (!walletApplicable) {
			return;
		}
		readWalletLink();
		flowCallsBeforeRequestOpened = WalletSimulator.flowCallTimestamps(driver).size();
		requestObject = WalletSimulator.fetchRequestObject(walletLink);
		ExtentReportManager.logStep("Wallet fetched the request object for client_id " + requestObject.clientId);
	}

	@When("a second wallet opens the same request")
	public void aSecondWalletOpensTheSameRequest() throws Exception {
		if (!walletApplicable) {
			return;
		}
		readWalletLink();
		try {
			WalletSimulator.fetchRequestObject(walletLink);
			secondWalletRejected = false;
		} catch (IllegalStateException e) {
			secondWalletRejected = true;
			ExtentReportManager.logStep("Second wallet was refused: " + e.getMessage());
		}
	}

	@Then("verify the second wallet gets an error and cannot open the request")
	public void verifyTheSecondWalletGetsAnErrorAndCannotOpenTheRequest() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(secondWalletRejected,
				"A second wallet could open a request that another wallet had already opened");
	}

	@Then("verify the wallet request is valid")
	public void verifyTheWalletRequestIsValid() throws Exception {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(requestObject.nonce != null && !requestObject.nonce.isBlank(),
				"Request object has no nonce");
		Assert.assertTrue(requestObject.clientId != null && !requestObject.clientId.isBlank(),
				"Request object has no client_id");
		Assert.assertNotNull(requestObject.dcqlQuery, "Request object has no dcql_query");
		Assert.assertNotNull(requestObject.credentialId, "dcql_query has no credential to present");
		// The backend leaves client_name out when the client's name is a translatable reference, so it is only
		// asserted when the environment's client has a plain name and walletExpectedClientName says which.
		String expectedClientName = EsignetConfigManager.getProperty("walletExpectedClientName", "").trim();
		if (expectedClientName.isEmpty()) {
			ExtentReportManager.logStep("client_metadata.client_name not asserted (walletExpectedClientName is blank); "
					+ "request carried: " + requestObject.clientName);
		} else {
			Assert.assertEquals(requestObject.clientName, expectedClientName,
					"client_metadata.client_name (relying party name) differs");
		}
		Assert.assertNotNull(requestObject.responseUri, "Request object has no response_uri");
	}

	@When("wallet shares a valid credential for the registered individual")
	public void walletSharesAValidCredentialForTheRegisteredIndividual() throws Exception {
		if (!walletApplicable) {
			return;
		}
		submitPresentation(new PresentationOptions(), resolveIndividualId());
	}

	@When("wallet submits a presentation signed by an issuer eSignet does not trust")
	public void walletSubmitsAPresentationSignedByAnIssuerESignetDoesNotTrust() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.untrustedIssuer = true;
		submitPresentation(options, resolveIndividualId());
	}

	@When("wallet submits a presentation with a claim changed after signing")
	public void walletSubmitsAPresentationWithAClaimChangedAfterSigning() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.tamperClaim = true;
		submitPresentation(options, resolveIndividualId());
	}

	@When("wallet submits a presentation of a credential type the login does not accept")
	public void walletSubmitsAPresentationOfACredentialTypeTheLoginDoesNotAccept() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.vct = "urn:esignet:automation:unsupported-credential-type";
		submitPresentation(options, resolveIndividualId());
	}

	@When("wallet submits a presentation for an individual that does not exist")
	public void walletSubmitsAPresentationForAnIndividualThatDoesNotExist() throws Exception {
		String unknownIndividual = String.valueOf(ThreadLocalRandom.current().nextLong(1_000_000_000L, 10_000_000_000L));
		submitPresentation(new PresentationOptions(), unknownIndividual);
	}

	@When("wallet declines the request")
	public void walletDeclinesTheRequest() throws Exception {
		if (!walletApplicable) {
			return;
		}
		submitResult = WalletSimulator.submitError(requestObject, "access_denied", "The user declined to share the credential");
		ExtentReportManager.logStep("Wallet reported access_denied, HTTP " + submitResult.statusCode);
	}

	@When("wallet reports that it holds no credential matching the request")
	public void walletReportsThatItHoldsNoCredentialMatchingTheRequest() throws Exception {
		if (!walletApplicable) {
			return;
		}
		// OpenID4VP: a wallet without the requested credentials answers access_denied.
		submitResult = WalletSimulator.submitError(requestObject, "access_denied",
				"The wallet holds no credential that matches the request");
		ExtentReportManager.logStep("Wallet reported that no credential matches, HTTP " + submitResult.statusCode);
	}

	@When("wallet submits a presentation for an individual the policy blocks")
	public void walletSubmitsAPresentationForAnIndividualThePolicyBlocks() throws Exception {
		String blocked = EsignetConfigManager.getProperty("walletBlockedIndividualId", "").trim();
		Assert.assertFalse(blocked.isEmpty(), "walletBlockedIndividualId is not set");
		submitPresentation(new PresentationOptions(), blocked);
	}

	@Then("verify wallet response is accepted and a response code is issued")
	public void verifyWalletResponseIsAcceptedAndAResponseCodeIsIssued() throws Exception {
		if (!walletApplicable) {
			return;
		}
		Assert.assertEquals(submitResult.statusCode / 100, 2,
				"Wallet response was rejected: HTTP " + submitResult.statusCode + " " + submitResult.body);
		Assert.assertNotNull(submitResult.redirectUri, "Response endpoint returned no redirect_uri: " + submitResult.body);
		responseCode = WalletSimulator.extractResponseCode(submitResult.redirectUri);
		Assert.assertTrue(responseCode != null && !responseCode.isBlank(),
				"redirect_uri carries no response_code: " + submitResult.redirectUri);
		codePageLink = submitResult.redirectUri;
	}

	@Then("verify wallet response is rejected without a response code")
	public void verifyWalletResponseIsRejectedWithoutAResponseCode() {
		if (!walletApplicable) {
			return;
		}
		String code = submitResult.redirectUri == null ? null : WalletSimulator.extractResponseCode(submitResult.redirectUri);
		Assert.assertTrue(code == null || code.isBlank(),
				"A response code was issued although the response should have been rejected: " + submitResult.body);
	}

	@When("wallet user code is obtained from the response code")
	public void walletUserCodeIsObtainedFromTheResponseCode() throws Exception {
		if (!walletApplicable) {
			return;
		}
		userCode = WalletSimulator.exchangeUserCode(codePageLink, responseCode, requestObject.state);
		userCodeIssuedAtMillis = System.currentTimeMillis();
		ExtentReportManager.logStep("One-time user code obtained for the phone page");
	}

	// ----------------------------------------------- desktop user code entry

	@Then("verify user code entry screen is displayed on the desktop")
	public void verifyUserCodeEntryScreenIsDisplayedOnTheDesktop() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForUserCodeEntry(Duration.ofSeconds(waitSeconds())),
				"Desktop did not move to the user code entry screen after the wallet response was verified");
	}

	@When("user enters the wallet user code on the desktop")
	public void userEntersTheWalletUserCodeOnTheDesktop() {
		typeOnDesktop(userCode);
	}

	@When("user enters a wrong wallet user code on the desktop")
	public void userEntersAWrongWalletUserCodeOnTheDesktop() {
		wrongCodesTyped++;
		typeOnDesktop(WalletUiParsers.wrongCodeLike(userCode, wrongCodesTyped));
	}

	@Then("verify the user code verify button stays disabled")
	public void verifyTheUserCodeVerifyButtonStaysDisabled() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.isUserCodeSubmitDisplayed(), "The Verify button is not on screen");
		Assert.assertFalse(walletLoginPage.isUserCodeSubmitEnabled(),
				"The Verify button can be pressed although the code is incomplete");
	}

	@When("user enters wrong wallet user codes until the attempts run out")
	public void userEntersWrongWalletUserCodesUntilTheAttemptsRunOut() {
		if (!walletApplicable) {
			return;
		}
		int maxAttempts = maxCodeAttempts();
		for (int attempt = 1; attempt <= maxAttempts; attempt++) {
			wrongCodesTyped++;
			typeOnDesktop(WalletUiParsers.wrongCodeLike(userCode, wrongCodesTyped));
			int answersBefore = WalletSimulator.flowCallTimestamps(driver).size();
			walletLoginPage.clickSubmitUserCode();
			if (attempt < maxAttempts) {
				// An error from an earlier attempt stays on the page until the next answer replaces it, so the error
				// alone cannot say that this attempt was answered. Wait for the answer to this submit first, then
				// for the error, and only then type the next code.
				Assert.assertTrue(waitForNewFlowAnswer(answersBefore, Duration.ofSeconds(15)),
						"The backend did not answer wrong code " + attempt);
				Assert.assertTrue(walletLoginPage.waitForWrongCodeFeedback(messageText("invalidUserCode"),
						Duration.ofSeconds(15)), "No error was shown after wrong code " + attempt);
			}
		}
	}

	/** True once the browser has recorded more flow responses than {@code answersBefore}: the submit was answered. */
	private boolean waitForNewFlowAnswer(int answersBefore, Duration timeout) {
		long deadline = System.currentTimeMillis() + timeout.toMillis();
		while (System.currentTimeMillis() < deadline) {
			if (WalletSimulator.flowCallTimestamps(driver).size() > answersBefore) {
				return true;
			}
			pause(1);
		}
		return false;
	}

	@When("user enters a wallet user code that {string} on the desktop")
	public void userEntersAWalletUserCodeThatOnTheDesktop(String kind) {
		attemptsBeforeShortCode = walletLoginPage.readAttemptsLeft();
		typeOnDesktop(WalletUiParsers.malformedCode(userCode, kind));
	}

	@When("user submits the wallet user code")
	public void userSubmitsTheWalletUserCode() {
		if (!walletApplicable) {
			return;
		}
		walletLoginPage.clickSubmitUserCode();
	}

	@Then("verify an error is shown for the wrong code")
	public void verifyAnErrorIsShownForTheWrongCode() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForWrongCodeFeedback(messageText("invalidUserCode"), Duration.ofSeconds(15)),
				"No error is shown for the wrong user code");
		Assert.assertTrue(walletLoginPage.isUserCodeEntryDisplayed(),
				"The user code entry was left after one wrong code although attempts remain");
	}

	@When("user waits until the wallet user code has expired")
	public void userWaitsUntilTheWalletUserCodeHasExpired() {
		long expirySeconds = Long.parseLong(EsignetConfigManager.getProperty("walletUserCodeExpirySeconds", "60"));
		long waitMillis = userCodeIssuedAtMillis + (expirySeconds + 5L) * 1000L - System.currentTimeMillis();
		ExtentReportManager.logStep("Waiting " + Math.max(0, waitMillis / 1000) + "s for the user code to run out");
		if (waitMillis > 0) {
			pause((waitMillis + 999) / 1000);
		}
	}

	@Then("verify the expired user code is refused")
	public void verifyTheExpiredUserCodeIsRefused() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForCodeRefusal(messageText("invalidUserCode"), Duration.ofSeconds(20)),
				"Nothing refused the expired user code: no error, no expired screen and the user is not back on the "
						+ "relying party");
		Assert.assertFalse(new ConsentPage(driver).isConsentScreenDisplayedNow(), "An expired user code logged the user in");
	}

	@Then("verify the wrong code error is shown and the attempts left go down")
	public void verifyTheWrongCodeErrorIsShownAndTheAttemptsLeftGoDown() {
		if (!walletApplicable) {
			return;
		}
		int expected = maxCodeAttempts() - wrongCodesTyped;
		Assert.assertTrue(walletLoginPage.waitForUserCodeError(Duration.ofSeconds(10)),
				"No error is shown for the wrong user code");
		Assert.assertTrue(walletLoginPage.waitForAttemptsLeft(expected, Duration.ofSeconds(10)),
				"Expected " + expected + " attempt(s) left on screen but found " + walletLoginPage.readAttemptsLeft());
		verifyMessage("userCodeMismatch");
	}

	@Then("verify the user code entry still shows the same attempts left")
	public void verifyTheUserCodeEntryStillShowsTheSameAttemptsLeft() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.isUserCodeEntryDisplayed(), "The user code entry screen was left");
		if (attemptsBeforeShortCode >= 0) {
			Assert.assertEquals(walletLoginPage.readAttemptsLeft(), attemptsBeforeShortCode,
					"Typing an incomplete code used up an attempt");
		}
	}

	@Then("verify the login ends after too many wrong codes")
	public void verifyTheLoginEndsAfterTooManyWrongCodes() {
		if (!walletApplicable) {
			return;
		}
		String endMessage = messageText("tooManyAttempts");
		Assert.assertTrue(walletLoginPage.waitForLoginToEnd(endMessage, Duration.ofSeconds(30)),
				"The login did not end after " + maxCodeAttempts() + " wrong codes: the user is neither back on "
						+ "the relying party nor shown '" + endMessage + "'");
	}

	@When("user waits for the wallet user code countdown to end")
	public void userWaitsForTheWalletUserCodeCountdownToEnd() {
		int seconds = walletLoginPage.readUserCodeCountdownSeconds();
		if (seconds <= 0) {
			seconds = Integer.parseInt(EsignetConfigManager.getProperty("walletUserCodeExpirySeconds", "120"));
		}
		waitBudgetSeconds = seconds + 30L;
		ExtentReportManager.logStep("Waiting up to " + waitBudgetSeconds + "s for the user code countdown to end");
	}

	@Then("verify the user code expired screen is shown")
	public void verifyTheUserCodeExpiredScreenIsShown() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForUserCodeExpiredScreen(Duration.ofSeconds(waitBudgetSeconds)),
				"The 'code has expired' screen was not shown within " + waitBudgetSeconds + "s");
		Assert.assertTrue(walletLoginPage.isUserCodeRestartButtonDisplayed(), "The Start again button is not shown");
		verifyMessage("userCodeExpired");
	}

	@When("user waits until the user code countdown shows {int} seconds or less")
	public void userWaitsUntilTheUserCodeCountdownShowsSecondsOrLess(int seconds) {
		int expiry = Integer.parseInt(EsignetConfigManager.getProperty("walletUserCodeExpirySeconds", "60"));
		if (walletLoginPage.readUserCodeCountdownSeconds() < 0) {
			// The page shows no countdown (the backend has not sent the code's expiry), but the code still lives
			// for walletUserCodeExpirySeconds from the moment it was issued: wait by the clock instead.
			long waitMillis = userCodeIssuedAtMillis + (expiry - seconds) * 1000L - System.currentTimeMillis();
			ExtentReportManager.logStep("No user code countdown on the page: waiting " + Math.max(0, waitMillis / 1000)
					+ "s by the clock until " + seconds + " seconds are left");
			if (waitMillis > 0) {
				pause((waitMillis + 999) / 1000);
			}
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForUserCodeCountdownAtMost(seconds, Duration.ofSeconds(expiry + 30L)),
				"The user code countdown never showed " + seconds + " seconds or less");
	}

	// ----------------------------------------------- the phone's code page

	@When("the phone page link is {string} in a new browser tab")
	public void thePhonePageLinkIsInANewBrowserTab(String kind) {
		if (!walletApplicable) {
			return;
		}
		Assert.assertNotNull(codePageLink, "There is no code page link: the wallet response was not accepted");
		String link;
		boolean differentBrowser = false;
		switch (kind) {
		case "opened for the first time":
			// A different browser: it has no same-device secret, so the page shows the code instead of finishing the login.
			if (!walletLoginPage.canSimulateDifferentBrowser()) {
				walletApplicable = false;
				ExtentReportManager.notApplicable("A different browser can only be simulated on a local Chrome or Edge, "
						+ "not on this driver (for example BrowserStack)");
				return;
			}
			differentBrowser = true;
			link = codePageLink;
			break;
		case "opened again":
			link = codePageLink;
			break;
		case "opened in the browser the login started in":
			Assert.assertTrue(walletLoginPage.hasSameDeviceBinding(),
					"The login page stored no same-device secret in this browser, so there is no same device to show");
			link = codePageLink;
			break;
		case "changed at its last character":
			link = WalletUiParsers.withLastCharacterChanged(codePageLink);
			break;
		default:
			throw new IllegalArgumentException("Unknown phone page link kind: '" + kind + "'");
		}
		String target = WalletUiParsers.withOrigin(link, codePageOrigin());
		String handleBefore = differentBrowser ? walletLoginPage.openInNewTabAsDifferentBrowser(target)
				: walletLoginPage.openInNewTab(target);
		if (desktopTab == null) {
			desktopTab = handleBefore;
		}
		ExtentReportManager.logStep("Opened the phone page link in a new tab (" + kind + ")");
	}

	@Then("verify the phone page shows that the login is complete")
	public void verifyThePhonePageShowsThatTheLoginIsComplete() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.isCodePageCompletedDisplayed(Duration.ofSeconds(waitSeconds())),
				"The phone page does not say the login is complete although it was opened in the browser the login "
						+ "started in");
		Assert.assertNull(walletLoginPage.readPhoneUserCode(Duration.ofSeconds(2)),
				"The phone page shows a login code although the login should have finished on this device");
	}

	@When("user returns to the desktop browser tab")
	public void userReturnsToTheDesktopBrowserTab() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertNotNull(desktopTab, "No phone page was opened, so there is no desktop tab to return to");
		walletLoginPage.closeTabAndSwitchTo(desktopTab);
		desktopTab = null;
	}

	@Then("verify the phone page shows the login code and how to use it")
	public void verifyThePhonePageShowsTheLoginCodeAndHowToUseIt() throws Exception {
		if (!walletApplicable) {
			return;
		}
		String code = walletLoginPage.readPhoneUserCode(Duration.ofSeconds(waitSeconds()));
		Assert.assertNotNull(code, "The phone page shows no login code");
		// The response code is single use and the page has just spent it, so the shown code cannot be compared with
		// a second exchange; its shape is checked instead.
		Assert.assertTrue(code.trim().length() >= 4, "The login code on the phone page looks wrong: '" + code + "'");
		Assert.assertTrue(walletLoginPage.isCodePageCopyButtonDisplayed(), "The Copy code button is not shown");
		Assert.assertTrue(walletLoginPage.isCodePageHowToDisplayed(), "The 'How to use it' steps are not shown");
		verifyMessage("userCodePageTitle");
	}

	@Then("verify the phone page shows that the link is no longer valid")
	public void verifyThePhonePageShowsThatTheLinkIsNoLongerValid() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.isCodePageLinkInvalidDisplayed(Duration.ofSeconds(waitSeconds())),
				"The phone page does not say the link is invalid");
		Assert.assertNull(walletLoginPage.readPhoneUserCode(Duration.ofSeconds(3)),
				"The phone page shows a login code although the link should be refused");
		verifyMessage("userCodePageInvalid");
	}

	// ----------------------------------------------- messages and ending the login

	@Then("verify the wallet message {string} is shown")
	public void verifyTheWalletMessageIsShown(String messageName) {
		if (!walletApplicable) {
			return;
		}
		verifyMessage(messageName);
	}

	@Then("verify user is taken back to the relying party home page and the login does not continue")
	public void verifyUserIsTakenBackToTheRelyingPartyHomePageAndTheLoginDoesNotContinue() {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForRelyingParty(Duration.ofSeconds(waitBudgetSeconds)),
				"The user was not taken back to the relying party within " + waitBudgetSeconds + "s");
	}

	@Then("verify the relying party home page shows the message {string}")
	public void verifyTheRelyingPartyHomePageShowsTheMessage(String messageName) {
		if (!walletApplicable) {
			return;
		}
		verifyMessage(messageName);
	}

	// -------------------------------------------------------------- helpers

	/** Reads the wallet link from the login page's flow responses, once. */
	private void readWalletLink() {
		if (walletLink == null) {
			walletLink = WalletSimulator.awaitWalletLink(driver, Duration.ofSeconds(60));
			logger.info("Wallet link captured from the UI: " + walletLink.walletUri + " / " + walletLink.requestUri);
		}
	}

	private void submitPresentation(PresentationOptions options, String individualId) throws Exception {
		if (!walletApplicable) {
			return;
		}
		Map<String, Object> claims = new LinkedHashMap<>();
		claims.put(EsignetConfigManager.getProperty("walletIndividualIdClaim", "uin"), individualId);
		String presentation = wallet().buildPresentation(requestObject, claims, options);
		submitResult = wallet().submitResponse(requestObject, presentation);
		ExtentReportManager.logStep("Wallet posted the presentation, HTTP " + submitResult.statusCode);
	}

	/** The wallet needs its issuer key only when it signs something, so it is set up on first use. */
	private WalletSimulator wallet() {
		if (wallet == null) {
			wallet = WalletSimulator.fromConfig();
		}
		return wallet;
	}

	private void typeOnDesktop(String code) {
		if (!walletApplicable) {
			return;
		}
		Assert.assertTrue(walletLoginPage.isUserCodeEntryDisplayed(), "The user code entry boxes are not on screen");
		walletLoginPage.enterUserCode(code);
	}

	/**
	 * Checks an on-screen message by its name. The text comes from the {@code walletMsg.<name>} property
	 * (the English texts of esignet-service/data/i18n/en.yaml). A blank property means "text not decided":
	 * nothing is asserted and the report says so. The texts are English, so on a run in another language
	 * nothing is asserted either.
	 */
	private void verifyMessage(String messageName) {
		// Same rule as the existing English-only title check: the configured texts are English.
		String language = System.getProperty("currentRunLanguage", "eng");
		if (!"eng".equalsIgnoreCase(language)) {
			ExtentReportManager.logStep("Message '" + messageName + "' is only checked on an English run (current: "
					+ language + ")");
			return;
		}
		String text = messageText(messageName);
		if (text.isEmpty()) {
			logger.warn("Message '" + messageName + "' is not asserted: walletMsg." + messageName + " is blank");
			ExtentReportManager.logStep("Message '" + messageName + "' NOT asserted: set walletMsg." + messageName
					+ " in config.properties once the final text is known");
			return;
		}
		Assert.assertTrue(walletLoginPage.waitForText(text, Duration.ofSeconds(20)),
				"The message '" + messageName + "' (\"" + text + "\") is not displayed");
	}

	private static String messageText(String messageName) {
		return EsignetConfigManager.getProperty("walletMsg." + messageName, "").trim();
	}

	/** How many wrong codes end the login: the story says 2 (the backend's default); the QA sheet says 3. */
	private static int maxCodeAttempts() {
		return Integer.parseInt(EsignetConfigManager.getProperty("walletMaxCodeAttempts", "2"));
	}

	/** The individual ID the credential is issued for: a configured override, else the prerequisite identity. */
	private String resolveIndividualId() {
		String configured = EsignetConfigManager.getProperty("walletIndividualId", "");
		if (configured != null && !configured.isBlank()) {
			return configured.trim();
		}
		String individualId = EsignetUtil.getPrerequisiteUinForBiometricLogin();
		Assert.assertTrue(individualId != null && !individualId.isBlank(),
				"No individual ID available for the wallet credential: set walletIndividualId or uin/mockUin");
		return individualId;
	}

	/**
	 * Origin that serves the code page, when it differs from the one the backend writes into the wallet's redirect
	 * (for example a local setup with the UI on one port and the backend on another). Blank = use the redirect as is.
	 */
	private static String codePageOrigin() {
		return EsignetConfigManager.getProperty("walletCodePageOrigin", "").trim();
	}

	private long waitSeconds() {
		return Long.parseLong(EsignetConfigManager.getProperty("walletUiWaitSeconds", "60"));
	}

	private static void pause(long seconds) {
		try {
			Thread.sleep(seconds * 1000L);
		} catch (InterruptedException e) {
			Thread.currentThread().interrupt();
			throw new IllegalStateException("Interrupted while waiting on the wallet screen", e);
		}
	}
}
