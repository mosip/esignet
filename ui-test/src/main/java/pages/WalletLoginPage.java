package pages;

import java.time.Duration;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import org.openqa.selenium.By;
import org.openqa.selenium.JavascriptExecutor;
import org.openqa.selenium.Keys;
import org.openqa.selenium.NoSuchElementException;
import org.openqa.selenium.StaleElementReferenceException;
import org.openqa.selenium.TimeoutException;
import org.openqa.selenium.WebDriver;
import org.openqa.selenium.WebElement;
import org.openqa.selenium.WindowType;
import org.openqa.selenium.chromium.ChromiumDriver;
import org.openqa.selenium.chromium.ChromiumNetworkConditions;
import org.openqa.selenium.support.FindBy;
import org.openqa.selenium.support.ui.WebDriverWait;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import base.BasePage;
import utils.WalletUiParsers;

/**
 * Screens of the wallet login, as built in oidc-ui: the QR wait view ({@code QrCodeComponent}), the six box
 * user code entry on the desktop ({@code UserCodeComponent}) and the code page the phone browser opens
 * ({@code UserCodePage}). The wallet option on the login page ({@code #acr_wallet}) is found by
 * {@link LoginOptionsPage}.
 *
 * Everything is located by the {@code data-testid} attributes the components carry. The QR component also
 * publishes which screen it shows in {@code data-screen}: loading, error, waiting, scanned, received,
 * verifying, failed, expired or offline. Texts are checked through {@link #isTextDisplayed(String)}.
 */
public class WalletLoginPage extends BasePage {

	private static final Logger LOGGER = LoggerFactory.getLogger(WalletLoginPage.class);

	// The wallet option on the login page chooser (flow-esignet.yaml: acr_wallet).
	private static final By WALLET_OPTION = By.id("acr_wallet");

	// ----- QR wait view -----
	private static final By QR_COMPONENT = By.cssSelector("[data-testid='qr-code-component']");
	private static final By QR_COUNTDOWN = By.cssSelector("[data-testid='qr-code-countdown']");
	private static final By QR_RETRY = By.cssSelector("[data-testid='qr-code-retry-button']");

	@FindBy(css = "[data-testid='qr-code-frame']")
	WebElement walletQrCode;

	@FindBy(css = "[data-testid='qr-code-countdown']")
	WebElement qrCountdown;

	@FindBy(css = "[data-testid='qr-code-retry-button']")
	WebElement qrRetryButton;

	// ----- desktop user code entry -----
	private static final By DESKTOP_CODE_BOXES = By
			.cssSelector("[data-testid='user-code-component'] [data-testid^='user-code-box-']");
	private static final By USER_CODE_ERROR = By.cssSelector("[data-testid='user-code-error']");
	private static final By USER_CODE_HINT = By.cssSelector("[data-testid='user-code-hint']");
	private static final By USER_CODE_EXPIRY = By.cssSelector("[data-testid='user-code-expiry']");
	private static final By USER_CODE_EXPIRED = By.cssSelector("[data-testid='user-code-expired']");

	// The step's regular submit button; flow-esignet.yaml names it submit_user_code.
	@FindBy(css = "[data-testid='wla-submit-button'], #submit_user_code, button[type='submit']")
	WebElement userCodeSubmitButton;

	@FindBy(css = "[data-testid='user-code-restart-button']")
	WebElement userCodeRestartButton;

	// ----- the code page the phone browser opens -----
	private static final By CODE_PAGE_BOXES = By
			.cssSelector("[data-testid='user-code-page-code'] [data-testid^='user-code-box-']");
	private static final By CODE_PAGE_PLAIN = By.cssSelector("[data-testid='user-code-page-plain']");
	private static final By CODE_PAGE_CODE = By.cssSelector("[data-testid='user-code-page-code']");
	private static final By CODE_PAGE_INVALID = By.cssSelector("[data-testid='user-code-page-invalid']");
	private static final By CODE_PAGE_COMPLETED = By.cssSelector("[data-testid='user-code-page-completed']");
	private static final By CODE_PAGE_COPY = By.cssSelector("[data-testid='user-code-page-copy']");
	private static final By SHOW_MORE_OPTIONS = By.id("show-more-options");
	private static final By CODE_PAGE_HOW = By.cssSelector("[data-testid='user-code-page-how']");

	/** The sheet says no Refresh option is shown next to the QR code; this finds one by its text. */
	private static final By REFRESH_OPTION = By.xpath("//*[self::button or self::a][contains(translate("
			+ "normalize-space(.), 'REFRESH', 'refresh'), 'refresh')]");

	public WalletLoginPage(WebDriver driver) {
		super(driver);
	}

	// ----------------------------------------------------------- QR wait view

	/**
	 * True once the page offers a way into the wallet login: the wallet option on the chooser, or the QR view
	 * itself (the chooser is skipped when the wallet is the only login option of the request).
	 */
	public boolean waitForWalletEntryPoint(Duration timeout) {
		return waitFor(timeout, () -> isQrComponentPresent() || anyDisplayed(WALLET_OPTION));
	}

	public boolean isQrComponentPresent() {
		return !driver.findElements(QR_COMPONENT).isEmpty();
	}

	/** True once the QR component is on the page, for the case where the wallet is the only login option. */
	public boolean waitForQrComponent(Duration timeout) {
		return waitFor(timeout, () -> isQrComponentPresent());
	}

	/**
	 * Which screen the QR component shows now: loading, error, waiting, scanned, received, verifying, failed,
	 * expired or offline. Null when the component is not on the page.
	 */
	public String currentQrScreen() {
		List<WebElement> roots = driver.findElements(QR_COMPONENT);
		if (roots.isEmpty()) {
			return null;
		}
		try {
			return roots.get(0).getAttribute("data-screen");
		} catch (StaleElementReferenceException e) {
			return null;
		}
	}

	public boolean waitForQrScreen(String screen, Duration timeout) {
		return waitFor(timeout, () -> screen.equals(currentQrScreen()));
	}

	public boolean isQrCodeDisplayed() {
		return isElementVisible(walletQrCode, "Verified wallet QR code is displayed");
	}

	/** The countdown is shown when the element is visible and carries a number, such as 02:59. */
	public boolean isQrCountdownDisplayed() {
		if (!isElementVisible(qrCountdown, "Verified QR expiry countdown is displayed")) {
			return false;
		}
		return qrCountdown.getText().chars().anyMatch(Character::isDigit);
	}

	/** Seconds left on the QR countdown right now, or -1 when it is not shown or has no number. */
	public int readCountdownSeconds() {
		return readSeconds(QR_COUNTDOWN);
	}

	/** True when a Refresh option, or the Retry button of the failed and expired screens, is visible. */
	public boolean isRefreshOptionDisplayed() {
		return anyDisplayed(REFRESH_OPTION) || isRetryButtonDisplayed();
	}

	public boolean isRetryButtonDisplayed() {
		return anyDisplayed(QR_RETRY);
	}

	public void clickRetry() {
		clickOnElement(qrRetryButton, "Clicked on Retry in the wallet QR view");
	}

	// ----------------------------------------------- desktop user code entry

	/** True once the desktop poll sees Verified and swaps the QR for the code entry boxes. */
	public boolean waitForUserCodeEntry(Duration timeout) {
		return waitFor(timeout, () -> isUserCodeEntryDisplayed());
	}

	/**
	 * True once the page answers a wrong code with an error: the user code component's own error, or the flow's general
	 * error banner ({@code bannerText}, blank = not looked for).
	 */
	public boolean waitForWrongCodeFeedback(String bannerText, Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(USER_CODE_ERROR) || isBannerShown(bannerText));
	}

	/**
	 * True once an expired code is refused: an error, the "code has expired" screen, or the user is back on the relying
	 * party without a login (see {@link #isBackOnRelyingPartyWithoutLogin()}).
	 */
	public boolean waitForCodeRefusal(String bannerText, Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(USER_CODE_ERROR) || anyDisplayed(USER_CODE_EXPIRED)
				|| isBannerShown(bannerText) || isBackOnRelyingPartyWithoutLogin());
	}

	/**
	 * True when the user is back on the relying party and the page holds no authorization code. A relying party page
	 * with a code means the login succeeded, so it must not count as a refusal or an ended login; a refused login
	 * comes back with an error instead.
	 */
	public boolean isBackOnRelyingPartyWithoutLogin() {
		return isAlreadyOnRelyingParty() && !WalletUiParsers.hasAuthorizationCode(driver.getCurrentUrl());
	}

	private boolean isBannerShown(String bannerText) {
		return bannerText != null && !bannerText.isBlank() && isTextDisplayed(bannerText);
	}

	/** True when the Verify button is on screen and can be pressed (it stays disabled until every box is filled). */
	public boolean isUserCodeSubmitEnabled() {
		for (WebElement button : driver.findElements(By.cssSelector(
				"[data-testid='wla-submit-button'], #submit_user_code"))) {
			try {
				if (button.isDisplayed()) {
					return button.isEnabled();
				}
			} catch (StaleElementReferenceException e) {
				// Re-rendered while checking; the caller checks again.
				LOGGER.debug("Stale element while checking the Verify button: {}", e.getMessage());
			}
		}
		return false;
	}

	/** True when the Verify button is on screen (enabled or not). */
	public boolean isUserCodeSubmitDisplayed() {
		return anyDisplayed(By.cssSelector("[data-testid='wla-submit-button'], #submit_user_code"));
	}

	/**
	 * True once the wait is over without a login: the QR view shows an expired or failed screen, or the user is
	 * back on the relying party.
	 */
	public boolean waitForRequestToEnd(Duration timeout) {
		return waitFor(timeout, () -> {
			String screen = currentQrScreen();
			return "expired".equals(screen) || "failed".equals(screen) || isBackOnRelyingPartyWithoutLogin();
		});
	}

	/**
	 * True when the login page offers no wallet option: it is looked for on the page and, if the page folds some
	 * options away, after opening "More ways to sign in". Waits a moment for the options to load first.
	 */
	public boolean isWalletOptionAbsent(Duration optionsLoadTimeout) {
		waitFor(optionsLoadTimeout, () -> anyDisplayed(By.cssSelector("[id^='acr_']")) || anyDisplayed(SHOW_MORE_OPTIONS));
		for (WebElement more : driver.findElements(SHOW_MORE_OPTIONS)) {
			try {
				if (more.isDisplayed()) {
					more.click();
					break;
				}
			} catch (StaleElementReferenceException e) {
				// Re-rendered while clicking; the options are checked below either way.
				LOGGER.debug("Stale element while opening more login options: {}", e.getMessage());
			}
		}
		return !anyDisplayed(WALLET_OPTION) && !isQrComponentPresent();
	}

	/** True when the code boxes are on screen right now (no waiting). */
	public boolean isUserCodeEntryDisplayed() {
		for (WebElement box : driver.findElements(DESKTOP_CODE_BOXES)) {
			try {
				if (box.isDisplayed()) {
					return true;
				}
			} catch (StaleElementReferenceException e) {
				// Re-rendered while checking; the caller polls again.
				LOGGER.debug("Stale element while looking for the code boxes: {}", e.getMessage());
			}
		}
		return false;
	}

	/**
	 * Types a code into the boxes: first empties them all (Backspace empties a box, and on an empty box removes
	 * the character before it), then types one character into each box in turn. A character the boxes do not
	 * accept is dropped by the page and shows its "letters and numbers only" message.
	 */
	public void enterUserCode(String userCode) {
		List<WebElement> boxes = driver.findElements(DESKTOP_CODE_BOXES);
		if (boxes.isEmpty()) {
			throw new NoSuchElementException("The user code boxes are not on screen");
		}
		for (int i = boxes.size() - 1; i >= 0; i--) {
			boxes.get(i).sendKeys(Keys.BACK_SPACE, Keys.BACK_SPACE);
		}
		for (int i = 0; i < userCode.length() && i < boxes.size(); i++) {
			boxes.get(i).sendKeys(String.valueOf(userCode.charAt(i)));
		}
	}

	public void clickSubmitUserCode() {
		clickOnElement(userCodeSubmitButton, "Clicked on verify in the user code entry view");
	}

	/** Attempts left as shown in the pill under the boxes ("1 attempt left"), or -1 when none is shown. */
	public int readAttemptsLeft() {
		List<WebElement> hints = driver.findElements(USER_CODE_HINT);
		if (hints.isEmpty()) {
			return -1;
		}
		try {
			return WalletUiParsers.parseAttemptsLeft(hints.get(0).getText());
		} catch (StaleElementReferenceException e) {
			return -1;
		}
	}

	public boolean waitForAttemptsLeft(int attempts, Duration timeout) {
		return waitFor(timeout, () -> readAttemptsLeft() == attempts);
	}

	/** True once the boxes show their error line ("That code doesn't match" or "letters and numbers only"). */
	public boolean waitForUserCodeError(Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(USER_CODE_ERROR));
	}

	/** Seconds left on the code's countdown on the desktop, or -1 when it is not shown. */
	public int readUserCodeCountdownSeconds() {
		return readSeconds(USER_CODE_EXPIRY);
	}

	/** True once the code's countdown shows {@code seconds} or less, polling until {@code timeout}. */
	public boolean waitForUserCodeCountdownAtMost(int seconds, Duration timeout) {
		return waitFor(timeout, () -> {
			int left = readUserCodeCountdownSeconds();
			return left >= 0 && left <= seconds;
		});
	}

	/** True once the "This code has expired" screen with its Start again button is shown. */
	public boolean waitForUserCodeExpiredScreen(Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(USER_CODE_EXPIRED));
	}

	public boolean isUserCodeRestartButtonDisplayed() {
		return isElementVisible(userCodeRestartButton, "Verified Start again button is displayed");
	}

	// ----------------------------------------------- the phone's code page

	/**
	 * Opens {@code url} in a new browser tab, playing the phone browser that lands on the code page.
	 * Returns the handle of the tab to come back to.
	 */
	public String openInNewTab(String url) {
		String original = driver.getWindowHandle();
		driver.switchTo().newWindow(WindowType.TAB);
		driver.get(url);
		return original;
	}

	/** Closes the current tab and goes back to {@code handle}. */
	public void closeTabAndSwitchTo(String handle) {
		driver.close();
		driver.switchTo().window(handle);
	}

	/** The code the code page shows (in read-only boxes, or as plain text), or null when none appears in time. */
	public String readPhoneUserCode(Duration timeout) {
		String[] found = new String[1];
		boolean shown = waitFor(timeout, () -> {
			found[0] = readCodePageCode();
			return found[0] != null && !found[0].isBlank();
		});
		return shown ? found[0] : null;
	}

	public boolean isCodePageLinkInvalidDisplayed(Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(CODE_PAGE_INVALID));
	}

	/** The code page's "login complete" message: shown instead of a code when the browser that started the login opens it. */
	public boolean isCodePageCompletedDisplayed(Duration timeout) {
		return waitFor(timeout, () -> anyDisplayed(CODE_PAGE_COMPLETED));
	}

	/**
	 * Opens {@code url} in a new tab that behaves like a different browser. The login page keeps a same-device secret
	 * in this browser's local storage ({@code binding_key}); the code page sends it back, and the server then completes
	 * the login without a user code. Without it the code page shows the user code.
	 *
	 * Deleting the secret from the storage is not enough: the desktop tab that is still open writes it again every
	 * time its wait view refreshes, and loading the code page first would already send it. So the new tab gets a
	 * script that runs before the page's own scripts and makes only that tab read no secret. That needs a local
	 * Chrome or Edge; check {@link #canSimulateDifferentBrowser()} first, there is no weaker fallback.
	 */
	public String openInNewTabAsDifferentBrowser(String url) {
		if (!canSimulateDifferentBrowser()) {
			throw new IllegalStateException("A different browser can only be simulated on a local Chrome or Edge");
		}
		String original = driver.getWindowHandle();
		driver.switchTo().newWindow(WindowType.TAB);
		Map<String, Object> script = new HashMap<>();
		script.put("source", "(function () { var read = Storage.prototype.getItem;"
				+ " Storage.prototype.getItem = function (key) {"
				+ " return key === 'binding_key' ? null : read.apply(this, arguments); }; })();");
		((ChromiumDriver) driver).executeCdpCommand("Page.addScriptToEvaluateOnNewDocument", script);
		driver.get(url);
		return original;
	}

	/** True when a tab can be made to behave like a different browser (local Chrome or Edge only). */
	public boolean canSimulateDifferentBrowser() {
		return driver instanceof ChromiumDriver;
	}

	/** True while the same-device secret is stored in this browser. */
	public boolean hasSameDeviceBinding() {
		Object stored = ((JavascriptExecutor) driver).executeScript("return window.localStorage.getItem('binding_key');");
		return stored != null;
	}

	public boolean isCodePageCopyButtonDisplayed() {
		return anyDisplayed(CODE_PAGE_COPY);
	}

	public boolean isCodePageHowToDisplayed() {
		return anyDisplayed(CODE_PAGE_HOW);
	}

	// -------------------------------------------- text based, id independent

	/** True when a visible element has this text. */
	public boolean isTextDisplayed(String text) {
		return anyDisplayed(textLocator(text));
	}

	public boolean waitForText(String text, Duration timeout) {
		return waitFor(timeout, () -> isTextDisplayed(text));
	}

	/**
	 * True once the login has ended without success: the user is back on the relying party with no authorization code,
	 * or the page shows {@code endMessage}. Where a failed flow lands is decided inside the SDK, so either counts.
	 */
	public boolean waitForLoginToEnd(String endMessage, Duration timeout) {
		return waitFor(timeout, () -> isBackOnRelyingPartyWithoutLogin()
				|| (endMessage != null && !endMessage.isBlank() && isTextDisplayed(endMessage)));
	}

	/**
	 * True once the user is back on the relying party (left the eSignet pages) without a login, polling until
	 * {@code timeout}: the page carries no authorization code.
	 */
	public boolean waitForRelyingParty(Duration timeout) {
		return waitFor(timeout, () -> isBackOnRelyingPartyWithoutLogin());
	}

	// ---------------------------------------------------- network on and off

	/** Offline control only works on Chrome and Edge started locally, not on a remote driver. */
	public boolean isNetworkControlSupported() {
		return driver instanceof ChromiumDriver;
	}

	public void setOffline(boolean offline) {
		if (!offline) {
			((ChromiumDriver) driver).deleteNetworkConditions();
			return;
		}
		ChromiumNetworkConditions conditions = new ChromiumNetworkConditions();
		conditions.setOffline(true);
		((ChromiumDriver) driver).setNetworkConditions(conditions);
	}

	// -------------------------------------------------------------- helpers

	private interface Condition {
		boolean met();
	}

	private boolean waitFor(Duration timeout, Condition condition) {
		WebDriverWait wait = new WebDriverWait(driver, timeout);
		wait.pollingEvery(Duration.ofMillis(500));
		wait.ignoring(NoSuchElementException.class, StaleElementReferenceException.class);
		try {
			return wait.until(webDriver -> condition.met());
		} catch (TimeoutException e) {
			return false;
		}
	}

	private int readSeconds(By locator) {
		for (WebElement element : driver.findElements(locator)) {
			try {
				if (element.isDisplayed()) {
					return WalletUiParsers.parseCountdownSeconds(element.getText());
				}
			} catch (StaleElementReferenceException e) {
				// Re-rendered while reading; the caller reads again.
				LOGGER.debug("Stale element while reading a countdown: {}", e.getMessage());
			}
		}
		return -1;
	}

	private String readCodePageCode() {
		for (WebElement plain : driver.findElements(CODE_PAGE_PLAIN)) {
			if (plain.isDisplayed()) {
				return plain.getText().trim();
			}
		}
		List<WebElement> boxes = driver.findElements(CODE_PAGE_BOXES);
		if (boxes.isEmpty() || driver.findElements(CODE_PAGE_CODE).isEmpty()) {
			return null;
		}
		List<String> characters = new ArrayList<>();
		for (WebElement box : boxes) {
			String value = box.getAttribute("value");
			characters.add(value == null ? "" : value);
		}
		return String.join("", characters);
	}

	private boolean anyDisplayed(By locator) {
		for (WebElement element : driver.findElements(locator)) {
			try {
				if (element.isDisplayed()) {
					return true;
				}
			} catch (StaleElementReferenceException e) {
				// The element went away while checking; look at the next one.
				LOGGER.debug("Stale element while checking an element: {}", e.getMessage());
			}
		}
		return false;
	}

	/** An element that has a direct text node containing {@code text}, so hidden parents do not match. */
	private static By textLocator(String text) {
		return By.xpath("//*[text()[contains(normalize-space(.), " + WalletUiParsers.xpathLiteral(text) + ")]]");
	}
}
