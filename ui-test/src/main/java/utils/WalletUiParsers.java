package utils;

import java.net.URI;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Small pure helpers for the wallet login screens: read numbers out of on-screen text and build the wrong
 * user codes the code-entry scenarios type. No browser and no network, so they are unit tested on their own.
 */
public final class WalletUiParsers {

	private static final Pattern CLOCK = Pattern.compile("(\\d{1,2}):(\\d{2})(?::(\\d{2}))?");
	private static final Pattern MINUTES_SECONDS = Pattern.compile(
			"(\\d+)\\s*m(?:in(?:ute)?s?)?(?:\\s*(\\d+)\\s*s(?:ec(?:ond)?s?)?)?", Pattern.CASE_INSENSITIVE);
	private static final Pattern PLAIN_NUMBER = Pattern.compile("(\\d+)");
	private static final Pattern ATTEMPTS_BEFORE = Pattern.compile("(\\d+)\\s*(?:more\\s+)?attempts?\\s*(?:left|remaining)",
			Pattern.CASE_INSENSITIVE);
	private static final Pattern ATTEMPTS_AFTER = Pattern.compile("attempts?\\s*(?:left|remaining)\\s*[:\\-]?\\s*(\\d+)",
			Pattern.CASE_INSENSITIVE);

	private WalletUiParsers() {
	}

	/**
	 * Seconds shown by a countdown, or -1 when the text holds no number. Understands 02:00, 1:02:03, 1m 30s,
	 * 5 minutes, 120s, 45 seconds and a bare 120. Surrounding words such as "Expires in" are ignored.
	 */
	public static int parseCountdownSeconds(String text) {
		if (text == null) {
			return -1;
		}
		Matcher clock = CLOCK.matcher(text);
		if (clock.find()) {
			int first = Integer.parseInt(clock.group(1));
			int second = Integer.parseInt(clock.group(2));
			if (clock.group(3) != null) {
				return first * 3600 + second * 60 + Integer.parseInt(clock.group(3));
			}
			return first * 60 + second;
		}
		Matcher minutes = MINUTES_SECONDS.matcher(text);
		if (minutes.find()) {
			int seconds = minutes.group(2) == null ? 0 : Integer.parseInt(minutes.group(2));
			return Integer.parseInt(minutes.group(1)) * 60 + seconds;
		}
		Matcher plain = PLAIN_NUMBER.matcher(text);
		return plain.find() ? Integer.parseInt(plain.group(1)) : -1;
	}

	/** The number in "2 attempts left" or "Attempts left: 2", or -1 when the text shows no attempt count. */
	public static int parseAttemptsLeft(String text) {
		if (text == null) {
			return -1;
		}
		Matcher before = ATTEMPTS_BEFORE.matcher(text);
		if (before.find()) {
			return Integer.parseInt(before.group(1));
		}
		Matcher after = ATTEMPTS_AFTER.matcher(text);
		return after.find() ? Integer.parseInt(after.group(1)) : -1;
	}

	/** Milliseconds between each pair of consecutive timestamps. */
	public static List<Long> gapsMillis(List<Long> timestamps) {
		List<Long> gaps = new ArrayList<>();
		for (int i = 1; i < timestamps.size(); i++) {
			gaps.add(timestamps.get(i) - timestamps.get(i - 1));
		}
		return gaps;
	}

	/** The middle gap, which ignores one slow or fast outlier. Returns -1 for an empty list. */
	public static long medianMillis(List<Long> gaps) {
		if (gaps.isEmpty()) {
			return -1;
		}
		List<Long> sorted = new ArrayList<>(gaps);
		Collections.sort(sorted);
		int middle = sorted.size() / 2;
		return sorted.size() % 2 == 1 ? sorted.get(middle) : (sorted.get(middle - 1) + sorted.get(middle)) / 2;
	}

	/**
	 * A code of the same length and character kinds as {@code code}, but different at every position, so it
	 * is well formed yet wrong. Different {@code shift} values (1, 2, 3, ...) give different wrong codes.
	 * Digits, upper case and lower case letters keep their kind; anything else is left alone.
	 */
	public static String wrongCodeLike(String code, int shift) {
		if (shift < 1 || shift > 9) {
			throw new IllegalArgumentException("shift must be between 1 and 9");
		}
		StringBuilder wrong = new StringBuilder();
		for (char c : code.toCharArray()) {
			if (c >= '0' && c <= '9') {
				wrong.append((char) ('0' + (c - '0' + shift) % 10));
			} else if (c >= 'A' && c <= 'Z') {
				wrong.append((char) ('A' + (c - 'A' + shift) % 26));
			} else if (c >= 'a' && c <= 'z') {
				wrong.append((char) ('a' + (c - 'a' + shift) % 26));
			} else {
				wrong.append(c);
			}
		}
		return wrong.toString();
	}

	/**
	 * A code the entry field should refuse before it is submitted: {@code "is too short"} keeps only the
	 * first 3 characters (1 for a very short code); {@code "has a character not allowed"} replaces the LAST
	 * character with '#'. The not-allowed character goes last on purpose: the boxes drop it and show their
	 * "letters and numbers only" message, but the message disappears again as soon as another valid
	 * character is typed after it.
	 */
	public static String malformedCode(String code, String kind) {
		if ("is too short".equals(kind)) {
			return code.substring(0, Math.min(3, Math.max(1, code.length() - 1)));
		}
		if ("has a character not allowed".equals(kind)) {
			return code.substring(0, code.length() - 1) + "#";
		}
		throw new IllegalArgumentException("Unknown malformed code kind: '" + kind
				+ "'. Use \"is too short\" or \"has a character not allowed\".");
	}

	/** Quotes {@code text} as an XPath string literal, even when it holds a single or a double quote. */
	public static String xpathLiteral(String text) {
		if (!text.contains("'")) {
			return "'" + text + "'";
		}
		if (!text.contains("\"")) {
			return "\"" + text + "\"";
		}
		StringBuilder concat = new StringBuilder("concat(");
		String[] parts = text.split("'", -1);
		for (int i = 0; i < parts.length; i++) {
			if (i > 0) {
				concat.append(", \"'\", ");
			}
			concat.append("'").append(parts[i]).append("'");
		}
		return concat.append(")").toString();
	}

	/**
	 * The authorize URL with one value taken out of its {@code acr_values} parameter; every other parameter stays as it
	 * is. The URL is returned unchanged when it has no such value.
	 */
	public static String withoutAcrValue(String authorizeUrl, String acr) {
		int start = authorizeUrl.indexOf("acr_values=");
		if (start < 0) {
			return authorizeUrl;
		}
		int valueStart = start + "acr_values=".length();
		int end = authorizeUrl.indexOf('&', valueStart);
		String encoded = end < 0 ? authorizeUrl.substring(valueStart) : authorizeUrl.substring(valueStart, end);
		List<String> kept = new ArrayList<>();
		for (String value : URLDecoder.decode(encoded, StandardCharsets.UTF_8).trim().split("\\s+")) {
			if (!value.isEmpty() && !value.equals(acr)) {
				kept.add(value);
			}
		}
		String rebuilt = URLEncoder.encode(String.join(" ", kept), StandardCharsets.UTF_8).replace("+", "%20");
		return authorizeUrl.substring(0, valueStart) + rebuilt + (end < 0 ? "" : authorizeUrl.substring(end));
	}

	/**
	 * The link with its scheme and host replaced by those of {@code origin} (for example {@code http://localhost:3000}).
	 * Path, query and fragment stay. A blank origin returns the link unchanged. Needed when the page that shows the
	 * code is served from another origin than the one the backend writes into the redirect.
	 */
	public static String withOrigin(String link, String origin) {
		if (origin == null || origin.isBlank()) {
			return link;
		}
		URI target = URI.create(origin.trim());
		URI source = URI.create(link);
		StringBuilder rebuilt = new StringBuilder(target.getScheme() + "://" + target.getRawAuthority());
		if (source.getRawPath() != null) {
			rebuilt.append(source.getRawPath());
		}
		if (source.getRawQuery() != null) {
			rebuilt.append('?').append(source.getRawQuery());
		}
		if (source.getRawFragment() != null) {
			rebuilt.append('#').append(source.getRawFragment());
		}
		return rebuilt.toString();
	}

	/**
	 * True when the URL carries an OAuth authorization code ({@code code=...} in its query or fragment). A relying party
	 * page that holds one means the login succeeded; a refused login comes back with an {@code error} instead.
	 */
	public static boolean hasAuthorizationCode(String url) {
		if (url == null || url.isBlank()) {
			return false;
		}
		try {
			URI uri = URI.create(url);
			return hasCodeParameter(uri.getRawQuery()) || hasCodeParameter(uri.getRawFragment());
		} catch (IllegalArgumentException e) {
			return false;
		}
	}

	private static boolean hasCodeParameter(String parameters) {
		if (parameters == null || parameters.isBlank()) {
			return false;
		}
		for (String pair : parameters.split("&")) {
			int equals = pair.indexOf('=');
			if (equals > 0 && "code".equals(pair.substring(0, equals)) && equals < pair.length() - 1) {
				return true;
			}
		}
		return false;
	}

	/** The same link with its last character changed, as in "change the last character after #". */
	public static String withLastCharacterChanged(String link) {
		char last = link.charAt(link.length() - 1);
		char changed = last == 'a' ? 'b' : 'a';
		return link.substring(0, link.length() - 1) + changed;
	}
}
