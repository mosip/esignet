package utils;

import java.util.List;

import org.testng.Assert;
import org.testng.annotations.DataProvider;
import org.testng.annotations.Test;

/** Offline checks of the small helpers the wallet login scenarios use. No browser or config needed. */
public class WalletUiParsersTest {

	@DataProvider(name = "countdowns")
	public Object[][] countdowns() {
		return new Object[][] { { "02:00", 120 }, { "2:05", 125 }, { "Expires in 01:59", 119 }, { "01:02:03", 3723 },
				{ "120s", 120 }, { "1m 30s", 90 }, { "5 minutes", 300 }, { "45 seconds", 45 }, { "120", 120 },
				{ "no number here", -1 }, { "", -1 }, { null, -1 } };
	}

	@Test(dataProvider = "countdowns")
	public void countdownTextIsReadAsSeconds(String text, int expectedSeconds) {
		Assert.assertEquals(WalletUiParsers.parseCountdownSeconds(text), expectedSeconds);
	}

	@DataProvider(name = "attempts")
	public Object[][] attempts() {
		return new Object[][] { { "2 attempts left", 2 }, { "1 attempt left", 1 }, { "Attempts left: 2", 2 },
				{ "Wrong code. 2 more attempts remaining", 2 }, { "Wrong code", -1 }, { null, -1 } };
	}

	@Test(dataProvider = "attempts")
	public void attemptsLeftAreReadFromScreenText(String text, int expected) {
		Assert.assertEquals(WalletUiParsers.parseAttemptsLeft(text), expected);
	}

	@Test
	public void gapsAndMedianShowThePollingRate() {
		List<Long> gaps = WalletUiParsers.gapsMillis(List.of(1000L, 3500L, 6000L, 8400L, 18400L));

		Assert.assertEquals(gaps, List.of(2500L, 2500L, 2400L, 10000L));
		Assert.assertEquals(WalletUiParsers.medianMillis(gaps), 2500L, "one slow gap must not move the median");
		Assert.assertEquals(WalletUiParsers.medianMillis(List.of(2000L, 3000L)), 2500L);
		Assert.assertEquals(WalletUiParsers.medianMillis(List.of()), -1L);
		Assert.assertTrue(WalletUiParsers.gapsMillis(List.of(1000L)).isEmpty());
	}

	@Test
	public void wrongCodeHasTheSameShapeButDiffersAtEveryPosition() {
		String code = "482915";
		for (int shift = 1; shift <= 3; shift++) {
			String wrong = WalletUiParsers.wrongCodeLike(code, shift);
			Assert.assertEquals(wrong.length(), code.length());
			Assert.assertTrue(wrong.chars().allMatch(Character::isDigit), "digits should stay digits: " + wrong);
			for (int i = 0; i < code.length(); i++) {
				Assert.assertNotEquals(wrong.charAt(i), code.charAt(i));
			}
		}
		Assert.assertNotEquals(WalletUiParsers.wrongCodeLike(code, 1), WalletUiParsers.wrongCodeLike(code, 2));
		Assert.assertEquals(WalletUiParsers.wrongCodeLike("9", 1), "0", "digits wrap around");
	}

	@Test
	public void wrongCodeKeepsLettersAsLettersAndLeavesOtherCharactersAlone() {
		Assert.assertEquals(WalletUiParsers.wrongCodeLike("Az-9", 1), "Ba-0");
		Assert.assertEquals(WalletUiParsers.wrongCodeLike("Zz", 1), "Aa");
	}

	@Test
	public void malformedCodesBreakTheFormat() {
		Assert.assertEquals(WalletUiParsers.malformedCode("482915", "is too short"), "482");
		// The not-allowed character goes last so the boxes' message is still showing when the test looks.
		Assert.assertEquals(WalletUiParsers.malformedCode("482915", "has a character not allowed"), "48291#");
	}

	@Test(expectedExceptions = IllegalArgumentException.class)
	public void unknownMalformedKindIsRefused() {
		WalletUiParsers.malformedCode("482915", "is upside down");
	}

	@Test
	public void lastCharacterOfALinkIsChanged() {
		Assert.assertEquals(WalletUiParsers.withLastCharacterChanged("https://es.test/p#response_code=abc"),
				"https://es.test/p#response_code=aba");
		Assert.assertEquals(WalletUiParsers.withLastCharacterChanged("https://es.test/p#response_code=xya"),
				"https://es.test/p#response_code=xyb");
	}

	@Test
	public void oneAcrValueIsTakenOutOfAnAuthorizeUrl() {
		String url = "http://es.test/oauth2/authorize?client_id=c1&scope=openid%20profile&acr_values="
				+ "mosip%3Aidp%3Aacr%3Agenerated-code%20mosip%3Aidp%3Aacr%3Alinked-wallet%20mosip%3Aidp%3Aacr%3Apassword"
				+ "&claims=%7B%7D&ui_locales=en";
		String expected = "http://es.test/oauth2/authorize?client_id=c1&scope=openid%20profile&acr_values="
				+ "mosip%3Aidp%3Aacr%3Agenerated-code%20mosip%3Aidp%3Aacr%3Apassword&claims=%7B%7D&ui_locales=en";
		Assert.assertEquals(WalletUiParsers.withoutAcrValue(url, "mosip:idp:acr:linked-wallet"), expected);
	}

	@Test
	public void acrValueAtTheEndOfTheUrlAndMissingAcrAreHandled() {
		Assert.assertEquals(WalletUiParsers.withoutAcrValue(
				"http://es.test/a?acr_values=a%3Ab%20c%3Ad", "a:b"), "http://es.test/a?acr_values=c%3Ad");
		Assert.assertEquals(WalletUiParsers.withoutAcrValue("http://es.test/a?x=1", "a:b"), "http://es.test/a?x=1");
		Assert.assertEquals(WalletUiParsers.withoutAcrValue("http://es.test/a?acr_values=c%3Ad&x=1", "other"),
				"http://es.test/a?acr_values=c%3Ad&x=1");
	}

	@Test
	public void linkOriginIsReplacedOnlyWhenOneIsGiven() {
		String link = "http://localhost:8080/user-code?state=s1#response_code=abc";
		Assert.assertEquals(WalletUiParsers.withOrigin(link, "http://localhost:3000"),
				"http://localhost:3000/user-code?state=s1#response_code=abc");
		Assert.assertEquals(WalletUiParsers.withOrigin(link, " https://es.test "),
				"https://es.test/user-code?state=s1#response_code=abc");
		Assert.assertEquals(WalletUiParsers.withOrigin(link, ""), link);
		Assert.assertEquals(WalletUiParsers.withOrigin(link, null), link);
	}

	@Test
	public void authorizationCodeOnTheRelyingPartyMeansTheLoginSucceeded() {
		Assert.assertTrue(WalletUiParsers.hasAuthorizationCode("https://rp.test/userprofile?code=abc123&state=s1"));
		Assert.assertTrue(WalletUiParsers.hasAuthorizationCode("https://rp.test/cb#code=abc123"));
		Assert.assertTrue(WalletUiParsers.hasAuthorizationCode("https://rp.test/cb?state=s1&code=x"));
	}

	@Test
	public void aRefusedLoginOrAPageWithoutACodeIsNotASuccess() {
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode(
				"https://rp.test/userprofile?error=access_denied&error_description=failed&state=s1"));
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode("https://rp.test/userprofile?code="));
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode("https://rp.test/userprofile?authcode=1&xcode=2"));
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode("https://rp.test/"));
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode(""));
		Assert.assertFalse(WalletUiParsers.hasAuthorizationCode(null));
	}

	@Test
	public void xpathLiteralHandlesQuotes() {
		Assert.assertEquals(WalletUiParsers.xpathLiteral("Retry"), "'Retry'");
		Assert.assertEquals(WalletUiParsers.xpathLiteral("It's"), "\"It's\"");
		Assert.assertEquals(WalletUiParsers.xpathLiteral("a'b\"c"), "concat('a', \"'\", 'b\"c')");
	}
}
