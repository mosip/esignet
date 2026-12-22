package base;

import java.io.File;
import java.net.HttpURLConnection;
import java.net.URI;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.time.Duration;
import java.util.Collections;
import java.util.List;
import java.util.List;
import java.util.Objects;
import java.util.Set;

import org.openqa.selenium.Alert;
import org.openqa.selenium.By;
import org.openqa.selenium.JavascriptExecutor;
import org.openqa.selenium.Keys;
import org.openqa.selenium.NoAlertPresentException;
import org.openqa.selenium.NoSuchElementException;
import org.openqa.selenium.OutputType;
import org.openqa.selenium.StaleElementReferenceException;
import org.openqa.selenium.TakesScreenshot;
import org.openqa.selenium.TimeoutException;
import org.openqa.selenium.WebDriver;
import org.openqa.selenium.WebElement;
import org.openqa.selenium.interactions.Actions;
import org.openqa.selenium.support.PageFactory;
import org.openqa.selenium.support.ui.ExpectedConditions;
import org.openqa.selenium.support.ui.WebDriverWait;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import com.aventstack.extentreports.Status;

import io.mosip.testrig.apirig.utils.AdminTestUtil;
import io.mosip.testrig.apirig.utils.NotificationListener;
import utils.ClaimsUtil;
import utils.EsignetConfigManager;
import utils.EsignetUtil;
import utils.ExtentReportManager;
import utils.WaitUtil;

public class BasePage {
	protected WebDriver driver;
	private static final Logger LOGGER = LoggerFactory.getLogger(BasePage.class);
	/** Mock-identity-system always issues this OTP; not configurable. */
	private static final String MOCK_PLUGIN_OTP = "111111";

	public BasePage(WebDriver driver) {
		this.driver = driver;
		PageFactory.initElements(driver, this);
	}

	private void logStep(String description, WebElement element) {
		ExtentReportManager.getTest().log(Status.INFO,
				description + "<details><summary>Locator Details</summary><pre>" + element + "</pre></details>");
	}

	private void logStep(String description, By locator) {
		ExtentReportManager.getTest().log(Status.INFO, description + "<details><summary>Locator Details</summary><pre>"
				+ formatLocator(locator) + "</pre></details>");
	}

	private String formatLocator(By locator) {
		String locatorStr = locator.toString();
		if (locatorStr.contains(": ")) {
			String[] parts = locatorStr.split(": ", 2);
			String method = parts[0].replace("By.", "");
			String value = parts[1];
			return "By." + method + "(\"" + value + "\")";
		}
		return locatorStr;
	}

	private String describeElement(WebElement element) {
		try {
			String contentDesc = element.getAttribute("content-desc");
			String id = element.getAttribute("resource-id");
			String text = element.getText();
			if (contentDesc != null && !contentDesc.isEmpty()) {
				return "\"" + contentDesc + "\"";
			} else if (text != null && !text.isEmpty()) {
				return "\"" + text + "\"";
			} else if (id != null && !id.isEmpty()) {
				return "\"" + id.substring(id.lastIndexOf("/") + 1) + "\"";
			} else {
				return "[Unnamed element]";
			}
		} catch (Exception e) {
			return "[Element details unavailable]";
		}
	}

	public void waitForElementVisible(WebElement element) {
		WaitUtil.waitForVisibility(driver, element);
	}

	public WebElement waitForElementVisible(By locator) {
		WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()));
		return wait.until(ExpectedConditions.visibilityOfElementLocated(locator));
	}

	public void clickOnElement(WebElement element, String stepDesc) {
		try {
			try {
				waitForElementVisible(element);
			} catch (org.openqa.selenium.StaleElementReferenceException stale) {

				waitForElementVisible(element);
			}

			try {
				clickWithJsFallback(element);
			} catch (org.openqa.selenium.StaleElementReferenceException stale) {

				waitForElementVisible(element);
				clickWithJsFallback(element);
			}
			logStep(stepDesc, element);
			LOGGER.info("Clicking on element: {}", element);
		} catch (Exception e) {

			ExtentReportManager.getTest().log(Status.FAIL, "Failed to click on element: " + describeElement(element));
			throw e;
		}
	}

	private void clickWithJsFallback(WebElement element) {
		try {
			element.click();
		} catch (org.openqa.selenium.ElementClickInterceptedException intercepted) {

			((org.openqa.selenium.JavascriptExecutor) driver).executeScript("arguments[0].click();", element);
		}
	}

	protected static String toXpathLiteral(String value) {
		if (!value.contains("'")) {
			return "'" + value + "'";
		}
		if (!value.contains("\"")) {
			return "\"" + value + "\"";
		}
		String[] parts = value.split("'", -1);
		StringBuilder concatExpr = new StringBuilder("concat('");
		for (int i = 0; i < parts.length; i++) {
			concatExpr.append(parts[i]);
			if (i < parts.length - 1) {
				concatExpr.append("', \"'\", '");
			}
		}
		concatExpr.append("')");
		return concatExpr.toString();
	}

	protected void enterOtpDigits(List<WebElement> otpInputFields, String otp,
			java.util.function.BiConsumer<WebElement, Character> digitEntry) {
		if (otp.length() > otpInputFields.size()) {
			throw new IllegalArgumentException(
					"OTP length " + otp.length() + " exceeds rendered inputs " + otpInputFields.size());
		}
		for (int i = 0; i < otp.length(); i++) {
			digitEntry.accept(otpInputFields.get(i), otp.charAt(i));
		}
	}

	public void clickWhenClickable(WebElement element) {
		WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(30));
		WebElement stableElement = wait
				.until(ExpectedConditions.refreshed(ExpectedConditions.elementToBeClickable(element)));
		stableElement.click();
	}

	/** True when the captcha on the page already holds a token, so it does not have to be solved again. */
	public boolean isCaptchaSolved() {
		try {
			Object tokenLength = ((JavascriptExecutor) driver).executeScript(
					"var el = document.querySelector('[name=g-recaptcha-response], [name=h-captcha-response]');"
							+ " return el ? el.value.length : 0;");
			return tokenLength instanceof Long && (Long) tokenLength > 0;
		} catch (Exception e) {
			// Treated as "not solved" so the caller goes on to solve it; the token itself is never logged.
			LOGGER.debug("Could not inspect the captcha token state: {}", e.getMessage());
			return false;
		}
	}

	public void solveRecaptchaIfPresent() {
		List<WebElement> frames = driver.findElements(
				By.cssSelector("iframe[title*='captcha' i], iframe[src*='hcaptcha'], iframe[src*='recaptcha']"));
		if (frames.isEmpty() || isCaptchaSolved()) {
			return;
		}
		try {
			driver.switchTo().frame(frames.get(0));
			WebElement checkbox = new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()))
					.until(ExpectedConditions.elementToBeClickable(By.cssSelector("#recaptcha-anchor, #checkbox")));
			checkbox.click();
		} catch (Exception e) {
			LOGGER.warn("Could not click the captcha checkbox - proceeding anyway since submission isn't "
					+ "gated on it: {}", e.getMessage());
		} finally {
			driver.switchTo().defaultContent();
		}
		try {
			new WebDriverWait(driver, Duration.ofSeconds(10)).until(webDriver -> {
				Object tokenLength = ((JavascriptExecutor) webDriver).executeScript(
						"var el = document.querySelector('[name=g-recaptcha-response], [name=h-captcha-response]');"
								+ " return el ? el.value.length : 0;");
				return tokenLength instanceof Long && (Long) tokenLength > 0;
			});
		} catch (TimeoutException e) {
			LOGGER.warn("No captcha token obtained within 10s - proceeding anyway since submission isn't "
					+ "gated on it.");
		}
	}

	public void navigateToStoredAuthorizeUrl() {
		if (authorizeUrl == null || authorizeUrl.isBlank() || authorizeUrlTampered) {
			throw new IllegalStateException("No fresh stored authorize URL is available for navigation");
		}
		driver.get(authorizeUrl);
		if (!waitForEsignetLoginLanding(30)) {
			throw new IllegalStateException("Stored authorize URL did not land on a real login page: " + authorizeUrl);
		}
	}

	protected boolean isOnEsignetLoginPage() {
		return isOnEsignetLoginPage(driver);
	}

	// ---------------------------------------------------------------------
	// Login ID type dropdown (SELECT_LOGIN_ID in flow-esignet.yaml).
	// One combobox button replaces the old login_id_* buttons. Its options are
	// in the DOM only while the list is open, each with data-value set to the
	// flow value (login_id_uin, login_id_mobile, login_id_email).
	// The button's data-value holds the selected option's value. Picking an
	// option submits the flow, so wait for data-value to change afterwards.
	// ---------------------------------------------------------------------

	public static final String LOGIN_ID_UIN = "login_id_uin";
	public static final String LOGIN_ID_MOBILE = "login_id_mobile";
	public static final String LOGIN_ID_EMAIL = "login_id_email";

	protected static final By LOGIN_ID_DROPDOWN = By.cssSelector(
			"button.login-id-dropdown__trigger[role='combobox']");
	private static final String LOGIN_ID_OPTION_CSS =
			"ul.login-id-dropdown__list li[role='option'][data-value='%s']";

	protected WebElement findVisibleLoginIdDropdown() {
		for (WebElement dropdown : driver.findElements(LOGIN_ID_DROPDOWN)) {
			try {
				if (dropdown.isDisplayed()) {
					return dropdown;
				}
			} catch (StaleElementReferenceException ignored) {

			}
		}
		return null;
	}

	public boolean isLoginIdDropdownVisible() {
		return findVisibleLoginIdDropdown() != null;
	}

	/** The selected login ID type's flow value, or null when none is shown. */
	public String getSelectedLoginIdType() {
		WebElement dropdown = findVisibleLoginIdDropdown();
		if (dropdown == null) {
			return null;
		}
		String value = dropdown.getAttribute("data-value");
		return value == null || value.isBlank() ? null : value;
	}

	public boolean isLoginIdTypeSelected(String value) {
		return value != null && value.equals(getSelectedLoginIdType());
	}

	private boolean isLoginIdDropdownOpen(WebElement dropdown) {
		return "true".equals(dropdown.getAttribute("aria-expanded"));
	}

	protected void openLoginIdDropdown() {
		WebElement dropdown = findVisibleLoginIdDropdown();
		if (dropdown == null) {
			throw new IllegalStateException("Login ID dropdown is not visible. URL: " + driver.getCurrentUrl());
		}
		if (isLoginIdDropdownOpen(dropdown)) {
			return;
		}
		// A native click: a script click counts as a keyboard activation and
		// would pick the active option instead of toggling the list.
		dropdown.click();
		new WebDriverWait(driver, Duration.ofSeconds(5))
				.pollingEvery(Duration.ofMillis(100))
				.ignoring(StaleElementReferenceException.class)
				.until(d -> {
					WebElement trigger = findVisibleLoginIdDropdown();
					return trigger != null && isLoginIdDropdownOpen(trigger);
				});
	}

	protected void closeLoginIdDropdown() {
		WebElement dropdown = findVisibleLoginIdDropdown();
		if (dropdown != null && isLoginIdDropdownOpen(dropdown)) {
			dropdown.sendKeys(Keys.ESCAPE);
		}
	}

	private WebElement findEnabledLoginIdOption(String value) {
		for (WebElement option : driver.findElements(By.cssSelector(String.format(LOGIN_ID_OPTION_CSS, value)))) {
			try {
				if (option.isDisplayed() && !"true".equals(option.getAttribute("aria-disabled"))) {
					return option;
				}
			} catch (StaleElementReferenceException ignored) {

			}
		}
		return null;
	}

	/** Whether the dropdown offers this login ID type. Opens and closes the list. */
	public boolean isLoginIdTypeOffered(String value) {
		if (!isLoginIdDropdownVisible()) {
			return false;
		}
		if (isLoginIdTypeSelected(value)) {
			return true;
		}
		try {
			openLoginIdDropdown();
			return findEnabledLoginIdOption(value) != null;
		} finally {
			closeLoginIdDropdown();
		}
	}

	/**
	 * Selects a login ID type in the dropdown and waits for the flow to switch
	 * to it. Returns false, leaving the list closed, when it is not offered.
	 */
	public boolean selectLoginIdType(String value, String stepDesc) {
		if (isLoginIdTypeSelected(value)) {
			ExtentReportManager.getTest().log(Status.INFO, stepDesc + " - already selected");
			return true;
		}
		openLoginIdDropdown();
		WebElement option = findEnabledLoginIdOption(value);
		if (option == null) {
			closeLoginIdDropdown();
			return false;
		}
		clickOnElement(option, stepDesc);
		new WebDriverWait(driver, Duration.ofSeconds(10))
				.pollingEvery(Duration.ofMillis(200))
				.ignoring(StaleElementReferenceException.class)
				.until(d -> isLoginIdTypeSelected(value));
		return true;
	}

	protected boolean isOnEsignetLoginPage(WebDriver webDriver) {

		if (!webDriver.findElements(By.xpath("//*[contains(text(),'Something went wrong')]")).isEmpty()) {
			return false;
		}
		String url = webDriver.getCurrentUrl();
		if (url != null && (url.contains("authorize") || (url.contains("/login") && url.contains("esignet")))) {
			return true;
		}
		boolean landed = !webDriver.findElements(By.cssSelector("[id^='acr_']")).isEmpty()
				|| !webDriver.findElements(LOGIN_ID_DROPDOWN).isEmpty();
		if (landed) {
			return true;
		}
		// Sunbird KBI-only: bare /signin is not enough — require a KBI form landmark.
		// mosipid/mock never enter this branch (isKbiOnlyLogin() is false for them).
		if (!EsignetUtil.isKbiOnlyLogin()) {
			return false;
		}
		By kbiFieldSelector = By.cssSelector(
				"#policyNumber, #fullName, #dob, [name='policyNumber'], [name='fullName'], [name='dob']");
		return (url != null && url.contains("/signin") && !webDriver.findElements(kbiFieldSelector).isEmpty())
				|| !webDriver.findElements(By.id("form-submit-button")).isEmpty()
				|| !webDriver.findElements(kbiFieldSelector).isEmpty();
	}

	protected boolean waitForEsignetLoginLanding(int timeoutSeconds) {
		try {
			new WebDriverWait(driver, Duration.ofSeconds(timeoutSeconds))
					.until(driverInstance -> isOnEsignetLoginPage(driverInstance));
			return true;
		} catch (TimeoutException e) {
			return false;
		}
	}

	protected boolean tryNavigateToStoredAuthorizeUrl() {
		if (authorizeUrl == null || authorizeUrl.isBlank() || authorizeUrlTampered) {
			return false;
		}
		try {
			navigateToStoredAuthorizeUrl();
			return true;
		} catch (Exception e) {
			LOGGER.warn("Stored authorize URL navigation failed: {}", e.getMessage());
			return false;
		}
	}

	public void clickSignInWithEsignetOnRelyingPartyPortal() {
		if (isOnEsignetLoginPage()) {
			return;
		}

		By[] locators = {
				By.cssSelector("#sign-in-with-esignet button"),
				By.cssSelector("#sign-in-with-esignet a"),
				By.id("sign-in-with-esignet"),
				By.cssSelector("[class*='sign-in'] button, button[class*='sign-in']"),
				By.xpath("//*[self::button or self::a][contains(.,'eSignet') or contains(.,'e-Signet')]"),
				By.xpath(
						"//*[self::button or self::a][contains(translate(normalize-space(.),'ABCDEFGHIJKLMNOPQRSTUVWXYZ','abcdefghijklmnopqrstuvwxyz'),'sign in')]")
		};
		WebDriverWait quickWait = new WebDriverWait(driver, Duration.ofSeconds(5));
		String originalWindow = driver.getWindowHandle();
		Set<String> windowsBeforeClick = driver.getWindowHandles();
		Exception lastError = null;
		for (By locator : locators) {
			try {
				quickWait.until(ExpectedConditions.presenceOfElementLocated(locator));
			} catch (TimeoutException e) {
				continue;
			}
			try {
				WebElement button = quickWait.until(ExpectedConditions.elementToBeClickable(locator));
				clickOnElement(button, "Clicked Sign in with eSignet on the relying party");
				switchToNewWindowIfOpened(originalWindow, windowsBeforeClick);
				if (waitForEsignetLoginLanding(20)) {
					return;
				}
				lastError = new TimeoutException("Authorize/login page did not load after clicking Sign in with eSignet");
			} catch (Exception e) {
				lastError = e;
			}
		}
		if (tryNavigateToStoredAuthorizeUrl()) {
			return;
		}

		String rpBaseUrl = EsignetConfigManager.getproperty("baseurl");
		if (rpBaseUrl != null && !rpBaseUrl.isBlank()) {
			driver.get(rpBaseUrl);
			for (By locator : locators) {
				try {
					WebElement button = quickWait.until(ExpectedConditions.elementToBeClickable(locator));
					clickOnElement(button, "Clicked Sign in with eSignet on the relying party (after RP base URL reset)");
					switchToNewWindowIfOpened(originalWindow, windowsBeforeClick);
					if (waitForEsignetLoginLanding(20)) {
						return;
					}
				} catch (Exception e) {
					lastError = e;
				}
			}
		}
		throw new IllegalStateException("Sign in with eSignet button was not found on the relying party portal",
				lastError);
	}

	public boolean isAlreadyOnRelyingParty() {
		String currentUrl = driver.getCurrentUrl();
		String eSignetBaseUrl = EsignetConfigManager.getproperty("eSignetbaseurl");
		if (currentUrl == null || eSignetBaseUrl == null || eSignetBaseUrl.isBlank()) {
			return false;
		}
		try {
			URI currentUri = URI.create(currentUrl);
			URI eSignetUri = URI.create(eSignetBaseUrl);
			String currentHost = currentUri.getHost();
			String eSignetHost = eSignetUri.getHost();
			if (currentHost == null || eSignetHost == null || currentUrl.contains("/authorize")) {
				return false;
			}
			// Locally the relying party and eSignet share the localhost host, so tell them apart by port
			if (isLocalHost(currentHost) && isLocalHost(eSignetHost)) {
				return effectivePort(currentUri) != effectivePort(eSignetUri);
			}
			return !currentHost.equalsIgnoreCase(eSignetHost);
		} catch (IllegalArgumentException e) {
			return false;
		}
	}

	private static boolean isLocalHost(String host) {
		return host.equalsIgnoreCase("localhost") || host.equals("127.0.0.1") || host.equals("[::1]");
	}

	private static int effectivePort(URI uri) {
		if (uri.getPort() != -1) {
			return uri.getPort();
		}
		return "https".equalsIgnoreCase(uri.getScheme()) ? 443 : 80;
	}

	public boolean ensureFreshEsignetLoginPage(By landmark) {
		boolean landmarkPresent;
		try {
			new WebDriverWait(driver, Duration.ofSeconds(3))
					.until(ExpectedConditions.presenceOfElementLocated(landmark));
			landmarkPresent = true;
		} catch (TimeoutException e) {
			landmarkPresent = false;
		}
		if (landmarkPresent) {
			return true;
		}
		if (authorizeUrl == null) {
			return false;
		}
		String freshUrl = authorizeUrl.replaceFirst("nonce=[^&]*", "nonce=" + System.currentTimeMillis());

		driver.get(freshUrl);
		driver.manage().deleteAllCookies();
		driver.navigate().refresh();

		try {
			new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()))
					.until(ExpectedConditions.presenceOfElementLocated(landmark));
			return true;
		} catch (TimeoutException e) {
			LOGGER.warn("Fresh esignet login page navigation to {} did not surface landmark {} within {} seconds",
					freshUrl, landmark, EsignetConfigManager.getTimeout());
			return false;
		}
	}

	public boolean waitForRelyingPartyRedirectQuietly() {
		try {
			new WebDriverWait(driver, Duration.ofSeconds(45)).until(webDriver -> {
				return isAlreadyOnRelyingParty();
			});
			return true;
		} catch (TimeoutException e) {
			return false;
		}
	}

	public boolean waitForRelyingPartyRedirectOrElement(By elementLocator, int timeoutSeconds) {
		try {
			new WebDriverWait(driver, Duration.ofSeconds(timeoutSeconds)).until(webDriver -> {
				return isAlreadyOnRelyingParty() || !webDriver.findElements(elementLocator).isEmpty();
			});
		} catch (TimeoutException ignored) {

		}
		return isAlreadyOnRelyingParty();
	}

	public boolean isElementVisible(WebElement element, String stepDesc) {
		try {
			waitForElementVisible(element);
			logStep(stepDesc + " - Verified visibility", element);
			return element.isDisplayed();
		} catch (NoSuchElementException | TimeoutException e) {
			LOGGER.warn("Element not visible: {}", element);
			ExtentReportManager.getTest().log(Status.INFO, "Element not visible: " + describeElement(element));
			return false;
		}
	}

	public String getText(WebElement element, String stepDesc) {
		waitForElementVisible(element);
		String text = element.getText();
		logStep(stepDesc + " - Verified Text", element);
		LOGGER.info("Retrieved text: {}", text);
		return text;
	}

	public boolean isButtonEnabled(WebElement element, String stepDesc) {
		try {
			waitForElementVisible(element);
			boolean enabled = element.isEnabled();
			logStep(stepDesc + " - Verified Button", element);
			LOGGER.info("Button enabled status: {}", enabled);
			return enabled;
		} catch (NoSuchElementException | TimeoutException e) {
			LOGGER.warn("Element not visible: {}", element);
			ExtentReportManager.getTest().log(Status.INFO, "Element not visible: " + describeElement(element));
			return false;
		}
	}

	public void enterText(WebElement element, String text, String stepDesc) {
		if (isElementVisible(element, stepDesc)) {
			element.clear();
			element.sendKeys(text);
			logStep(stepDesc, element);
			LOGGER.info("Entered text into {}", describeElement(element));
		}
	}

	public void refreshBrowser(String stepDesc) {
		try {
			LOGGER.info("Refreshing browser");
			driver.navigate().refresh();
			ExtentReportManager.getTest().log(Status.INFO, stepDesc);
		} catch (Exception e) {
			LOGGER.error("Failed to refresh browser", e);
			ExtentReportManager.getTest().log(Status.FAIL,
					stepDesc + " - Failed to refresh browser: " + e.getMessage());
			throw e;
		}
	}

	public void browserBackButton(String stepDesc) {
		try {
			LOGGER.info("Navigating back");
			driver.navigate().back();
			ExtentReportManager.getTest().log(Status.INFO, stepDesc);
		} catch (Exception e) {
			LOGGER.error("Failed to navigate back", e);
			ExtentReportManager.getTest().log(Status.FAIL,
					stepDesc + " - Failed to navigate back: " + e.getMessage());
			throw e;
		}
	}

	public void uploadFile(WebElement element, String filePath, String stepDesc) {
		String absolutePath = Paths.get(System.getProperty("user.dir"), filePath).toString();
		waitForElementVisible(element);
		element.sendKeys(absolutePath);
		logStep(stepDesc + " - uploaded file: '" + absolutePath + "'", element);
		LOGGER.info("Uploading file: {}", absolutePath);
	}

	public void verifyHomePageLinks(List<WebElement> links) {
		for (WebElement link : links) {
			String url = link.getAttribute("href");
			if (url != null && !url.isEmpty()) {
				validateLink(url);
			}
		}
	}

	private void validateLink(String url) {
		try {
			HttpURLConnection httpConn = (HttpURLConnection) new URI(url).toURL().openConnection();
			httpConn.connect();
			int responseCode = httpConn.getResponseCode();

			if (responseCode >= 200 && responseCode < 300) {
				LOGGER.info("{} - Valid link (Status {})", url, responseCode);
			} else {
				LOGGER.warn("{} - Broken link (Status {})", url, responseCode);
			}
			httpConn.disconnect();
		} catch (Exception e) {
			LOGGER.error("{} - Exception occurred: {}", url, e.getMessage());
		}
	}

	public void acceptAlert() {
		try {
			WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()));
			Alert alert = wait.until(ExpectedConditions.alertIsPresent());
			LOGGER.info("Accepting alert: {}", alert.getText());
			alert.accept();
		} catch (NoAlertPresentException | TimeoutException e) {
			LOGGER.warn("No alert found to accept.");
		}
	}

	public void dismissAlert() {
		try {
			WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()));
			Alert alert = wait.until(ExpectedConditions.alertIsPresent());
			LOGGER.info("Dismissing alert: {}", alert.getText());
			alert.dismiss();
		} catch (NoAlertPresentException | TimeoutException e) {
			LOGGER.warn("No alert found to dismiss.");
		}
	}

	public void scrollToElement(WebElement element, String stepDesc) {
		JavascriptExecutor js = (JavascriptExecutor) driver;
		LOGGER.info("Scrolling to element: {}", element);
		js.executeScript("arguments[0].scrollIntoView(true);", element);
		logStep(stepDesc + " - Scrolled to Element", element);
	}

	public void jsClick(WebElement element, String stepDesc) {
		try {
			waitForElementVisible(element);
			logStep(stepDesc + " - Attempting click", element);
			LOGGER.info("Clicking element: {}", element);
			element.click();
		} catch (Exception e) {
			LOGGER.warn("Normal click failed, using JavaScript click.");
			JavascriptExecutor js = (JavascriptExecutor) driver;
			try {
				js.executeScript("arguments[0].click();", element);
				ExtentReportManager.getTest().log(Status.INFO,
						stepDesc + " - Fell back to JavaScript click for " + describeElement(element));
			} catch (Exception jsEx) {
				ExtentReportManager.getTest().log(Status.FAIL,
						stepDesc + " - JavaScript click fallback failed for " + describeElement(element));
				throw jsEx;
			}
		}
	}

	public void waitForPageToLoad() {
		WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(EsignetConfigManager.getTimeout()));
		wait.until(webDriver -> ((JavascriptExecutor) webDriver).executeScript("return document.readyState")
				.equals("complete"));
		LOGGER.info("Page fully loaded");
	}

	public void captureScreenshot(String filename) {
		try {
			TakesScreenshot ts = (TakesScreenshot) driver;
			File src = ts.getScreenshotAs(OutputType.FILE);
			File dest = new File(System.getProperty("user.dir") + "/screenshots/" + filename + ".png");
			Files.copy(src.toPath(), dest.toPath());
			LOGGER.info("Screenshot saved: {}", dest.getAbsolutePath());
		} catch (Exception e) {
			LOGGER.error("Failed to capture screenshot: {}", e.getMessage());
		}
	}

	public void enterTextJS(WebElement element, String text) {
		try {
			waitForElementVisible(element);

			((JavascriptExecutor) driver).executeScript("arguments[0].scrollIntoView({block: 'center'});", element);
			new Actions(driver).moveToElement(element).click().perform();
			((JavascriptExecutor) driver).executeScript("arguments[0].value = '';", element);

			Actions actions = new Actions(driver);
			for (char c : text.toCharArray()) {
				actions.sendKeys(String.valueOf(c)).pause(Duration.ofMillis(150));
			}
			actions.perform();

			((JavascriptExecutor) driver)
					.executeScript("arguments[0].dispatchEvent(new Event('input', { bubbles: true }));"
							+ "arguments[0].dispatchEvent(new Event('change', { bubbles: true }));"
							+ "arguments[0].blur();", element);

			String finalValue = element.getAttribute("value");
			if (!Objects.equals(finalValue, text)) {
				throw new RuntimeException(
						"Field value mismatch. Expected '" + text + "' but found '" + finalValue + "'.");
			}
		}

		catch (Exception e) {
			throw new RuntimeException("Failed to set filedvalue due to UI behavior", e);
		}
	}

	public void clearField(WebElement element) {
		waitForElementVisible(element);
		element.click();
		element.sendKeys(Keys.CONTROL + "a");
		element.sendKeys(Keys.DELETE);
	}

	public String getElementTagName(WebElement element) {
		waitForElementVisible(element);
		String text = element.getTagName();
		LOGGER.info("Retrieved text: {}", text);
		return text;
	}

	public static String authorizeUrl;

	public static String authorizeClientIdKey = "$ID:CreateOIDCClient_all_Valid_Smoke_sid_clientId$";

	public static String authorizeClientAssertion = "$CLIENT_ASSERTION_PAR_JWT$";

	public static boolean authorizeScopeOnlyScenario;

	public static String authorizeAcrValues;

	public static String authorizeUiLocales;

	public static boolean authorizeRequiresPkce;

	public static boolean parScenario;

	public static boolean authorizeUrlTampered;

	public static long authorizeSessionStartedAt;

	public String getAuthorizeUrl() {
		return authorizeUrl;
	}

	public void setAuthorizeUrl(String url) {
		authorizeUrl = url;
		ClaimsUtil.parseFromUrl(url);
	}

	public static void markAuthorizeSessionFresh() {
		authorizeSessionStartedAt = System.currentTimeMillis();
	}

	public List<String> getClaims(String type) {
		if (authorizeUrl == null) {
			LOGGER.warn("Authorize URL not set.");
			return Collections.emptyList();
		}

		if ("mandatory".equalsIgnoreCase(type)) {
			return ClaimsUtil.getMandatoryClaims();
		} else {
			return ClaimsUtil.getVoluntaryClaims();
		}
	}

	public boolean isElementDisplayed(WebElement element) {
		try {
			return element.isDisplayed();
		} catch (Exception e) {
			return false;
		}
	}

	public String getTooltipText(By iconLocator, By tooltipLocator) {
		WebDriverWait wait = new WebDriverWait(driver, Duration.ofSeconds(5));

		WebElement icon = wait.until(ExpectedConditions.visibilityOfElementLocated(iconLocator));
		new Actions(driver).moveToElement(icon).perform();

		String dispatchScript = "var el = arguments[0]; el.focus();"
				+ "el.dispatchEvent(new MouseEvent('mouseover', {bubbles:true}));"
				+ "el.dispatchEvent(new MouseEvent('mouseenter', {bubbles:true}));"
				+ "el.dispatchEvent(new FocusEvent('focus', {bubbles:true}));";
		((JavascriptExecutor) driver).executeScript(dispatchScript, icon);

		WebElement tooltip;
		try {
			tooltip = wait.until(ExpectedConditions.visibilityOfElementLocated(tooltipLocator));
		} catch (org.openqa.selenium.TimeoutException firstTimeout) {

			icon = wait.until(ExpectedConditions.visibilityOfElementLocated(iconLocator));
			((JavascriptExecutor) driver).executeScript(dispatchScript, icon);
			tooltip = wait.until(ExpectedConditions.visibilityOfElementLocated(tooltipLocator));
		}
		try {
			return tooltip.getText();
		} catch (org.openqa.selenium.StaleElementReferenceException stale) {

			tooltip = wait.until(ExpectedConditions.visibilityOfElementLocated(tooltipLocator));
			return tooltip.getText();
		}
	}

	protected void switchToNewWindowIfOpened(String originalWindow, Set<String> windowsBeforeClick) {
		switchToNewWindowIfOpened(driver, originalWindow, windowsBeforeClick);
	}

	public static void switchToNewWindowIfOpened(WebDriver driver, String originalWindow,
			Set<String> windowsBeforeClick) {
		try {
			new WebDriverWait(driver, Duration.ofSeconds(5))
					.until(driverInstance -> driverInstance.getWindowHandles().size() > windowsBeforeClick.size());
		} catch (org.openqa.selenium.TimeoutException ignored) {
			driver.switchTo().window(originalWindow);
			return;
		}
		for (String handle : driver.getWindowHandles()) {
			if (!windowsBeforeClick.contains(handle)) {
				driver.switchTo().window(handle);
				return;
			}
		}
	}

	/** Watermark SMTP messages from this moment so {@link #getOtp()} ignores older OTPs. */
	public static void markOtpRequestStart() {
		NotificationListener.markRequestStart();
	}

	/** Clear the SMTP OTP watermark after {@link #getOtp()} finishes (success or failure). */
	public static void markOtpRequestRemove() {
		NotificationListener.markRequestRemove();
	}

	/**
	 * Under {@code pluginToExecute=mock} (or actuator-detected mock), always
	 * {@value #MOCK_PLUGIN_OTP} — independent of {@code usePreConfiguredOtp} /
	 * {@code preconfiguredOtp}. Otherwise OTP is taken from mock SMTP
	 * ({@code smtpURL}), keyed by {@link EsignetUtil#getOtpNotificationAddress()}.
	 */
	public static String getOtp() {
		if (EsignetUtil.isMockPlugin()) {
			return mockPluginOtp();
		}
		return getOtp(EsignetUtil.getOtpNotificationAddress());
	}

	public static String getOtp(String address) {
		if (EsignetUtil.isMockPlugin()) {
			return mockPluginOtp();
		}
		ensureSmtpOtpPollTimeout();
		if (address == null || address.isBlank()) {
			throw new IllegalStateException(
					"Cannot fetch OTP from SMTP: set emailLoginId or uinPhoneNumber in config.properties");
		}
		String recipientType = address.contains("@") ? "email" : "phone";
		try {
			LOGGER.info("Fetching OTP from SMTP for recipient type {}", recipientType);
			try {
				ExtentReportManager.getTest().log(Status.INFO,
						"Fetching OTP from SMTP for recipient type " + recipientType);
			} catch (Exception e) {
				LOGGER.debug("Could not write OTP message to the Extent report", e);
			}
			String otp = NotificationListener.getOtp(address);
			if (otp == null || otp.isBlank()) {
				throw new IllegalStateException("No OTP received from SMTP for recipient type " + recipientType);
			}
			return otp;
		} finally {
			markOtpRequestRemove();
		}
	}

	private static String mockPluginOtp() {
		LOGGER.info("Using hardcoded mock-plugin OTP {}", MOCK_PLUGIN_OTP);
		try {
			ExtentReportManager.getTest().log(Status.INFO, "Using hardcoded mock-plugin OTP " + MOCK_PLUGIN_OTP);
		} catch (Exception e) {
			LOGGER.debug("Could not write OTP message to the Extent report", e);
		}
		return MOCK_PLUGIN_OTP;
	}

	/**
	 * {@code NotificationListener} waits {@link AdminTestUtil#getOtpExpTimeFromActuator()}
	 * seconds, which {@code Integer.parseInt}s an empty string when IDA actuator is
	 * down (Thunder). Seed the timeout from {@code otpExpirySeconds} first.
	 */
	private static void ensureSmtpOtpPollTimeout() {
		String configured = EsignetConfigManager.getProperty("otpExpirySeconds", "120");
		try {
			java.lang.reflect.Field field = AdminTestUtil.class.getDeclaredField("otpExpTime");
			field.setAccessible(true);
			Object current = field.get(null);
			if (current == null || current.toString().isBlank()) {
				field.set(null, configured);
			}
		} catch (ReflectiveOperationException e) {
			LOGGER.warn("Could not seed SMTP OTP poll timeout: {}", e.getMessage());
		}
	}

}
