package utils;

import java.io.FileNotFoundException;
import java.io.IOException;
import java.io.InputStream;
import java.net.URI;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.security.KeyStore;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.SecureRandom;
import java.security.cert.Certificate;
import java.security.interfaces.ECPrivateKey;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Collections;
import java.util.Enumeration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

import org.apache.log4j.Logger;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;
import org.json.JSONTokener;
import org.openqa.selenium.JavascriptExecutor;
import org.openqa.selenium.WebDriver;

import com.nimbusds.jose.EncryptionMethod;
import com.nimbusds.jose.JOSEObjectType;
import com.nimbusds.jose.JWEAlgorithm;
import com.nimbusds.jose.JWEHeader;
import com.nimbusds.jose.JWEObject;
import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.JWSObject;
import com.nimbusds.jose.JWSSigner;
import com.nimbusds.jose.Payload;
import com.nimbusds.jose.crypto.ECDHEncrypter;
import com.nimbusds.jose.crypto.ECDSASigner;
import com.nimbusds.jose.jwk.Curve;
import com.nimbusds.jose.jwk.ECKey;
import com.nimbusds.jose.jwk.gen.ECKeyGenerator;

/**
 * Plays the role of an OpenID4VP wallet for the wallet-login UI tests. A real wallet app cannot be
 * driven from Selenium, so the test sends the same HTTP calls the wallet would send:
 * <ol>
 * <li>fetch the signed request object (JAR) from the {@code request_uri} shown in the QR code</li>
 * <li>build an SD-JWT VC presentation bound to a holder key, with a KB-JWT over the request nonce and
 * client_id</li>
 * <li>post it to the {@code response_uri} ({@code direct_post}, or {@code direct_post.jwt} when the
 * request carries an encryption key)</li>
 * <li>exchange the {@code response_code} from the returned {@code redirect_uri} for the one-time user
 * code (what the phone browser does)</li>
 * </ol>
 * The credential is signed with an issuer key loaded from a PKCS12 keystore ({@code walletIssuer*}
 * properties). That issuer must be in the {@code trusted_issuers} of the wallet's verifier client in
 * the environment under test.
 */
public final class WalletSimulator {

	private static final Logger LOGGER = Logger.getLogger(WalletSimulator.class);

	private static final HttpClient HTTP = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(15))
			.followRedirects(HttpClient.Redirect.NEVER).build();
	private static final SecureRandom RANDOM = new SecureRandom();

	/** Only the SD-JWT VC format is built; JSON-LD VC is a later extension. */
	private static final List<String> SUPPORTED_FORMATS = List.of("dc+sd-jwt", "vc+sd-jwt");

	private final PrivateKey issuerKey;
	private final List<com.nimbusds.jose.util.Base64> issuerCertChain;
	private final String issuer;
	private final ECKey holderKey;

	private WalletSimulator(PrivateKey issuerKey, List<com.nimbusds.jose.util.Base64> issuerCertChain,
			String issuer, ECKey holderKey) {
		this.issuerKey = issuerKey;
		this.issuerCertChain = issuerCertChain;
		this.issuer = issuer;
		this.holderKey = holderKey;
	}

	/** For unit tests: a wallet that signs with a key the caller already holds, with no keystore or config. */
	static WalletSimulator create(PrivateKey issuerKey, List<com.nimbusds.jose.util.Base64> issuerCertChain,
			String issuer) throws Exception {
		return new WalletSimulator(issuerKey, issuerCertChain == null ? List.of() : issuerCertChain, issuer,
				new ECKeyGenerator(Curve.P_256).generate());
	}

	/** Decoded request object (JAR) as seen by the wallet. */
	public static final class RequestObject {
		public String clientId;
		public String nonce;
		public String state;
		public String responseUri;
		public String responseMode = "direct_post";
		public String credentialId;
		public String credentialFormat;
		public String vct;
		public String clientName;
		public JSONObject dcqlQuery;
		public JSONObject encryptionJwk;
		public String encryptionMethod = "A128GCM";
	}

	/** Wallet deep link details read from the desktop UI's flow response. */
	public static final class WalletLink {
		public String walletUri;
		public String requestUri;
		public String clientId;
	}

	public static final class SubmitResult {
		public int statusCode;
		public String body;
		public String redirectUri;
	}

	/**
	 * Ways to break the presentation on purpose, so a test can check that eSignet rejects it. A fresh
	 * instance builds a valid credential.
	 */
	public static final class PresentationOptions {
		/** Replaces the credential type (vct) the request asked for. */
		public String vct;
		/** Signs with a throw-away key (and issuer name) that eSignet has never heard of. */
		public boolean untrustedIssuer;
		/** Changes the first disclosed claim after the credential was signed. */
		public boolean tamperClaim;
		/** Seconds until the credential expires; a negative number gives an already expired credential. */
		public long validForSeconds = 3600;
	}

	// ------------------------------------------------------------------ setup

	/**
	 * Builds a wallet from the {@code walletIssuer*} config properties. Fails with a clear message when
	 * the issuer keystore is not configured, because the credential cannot be signed without it.
	 */
	public static WalletSimulator fromConfig() {
		String keystorePath = EsignetConfigManager.getProperty("walletIssuerKeystorePath", "");
		if (keystorePath == null || keystorePath.isBlank()) {
			throw new IllegalStateException("Wallet simulator needs an issuer keystore: set walletIssuerKeystorePath, "
					+ "walletIssuerKeystorePassword and walletIssuerKeyAlias in config.properties. The issuer must be "
					+ "listed in trusted_issuers of the wallet's verifier client (see ui-test README, wallet login).");
		}
		try {
			char[] password = EsignetConfigManager.getProperty("walletIssuerKeystorePassword", "").toCharArray();
			KeyStore keyStore = KeyStore.getInstance("PKCS12");
			try (InputStream in = openResource(keystorePath.trim())) {
				keyStore.load(in, password);
			}
			String alias = resolveKeyAlias(keyStore, EsignetConfigManager.getProperty("walletIssuerKeyAlias", ""));
			PrivateKey privateKey = (PrivateKey) keyStore.getKey(alias, password);
			if (!(privateKey instanceof ECPrivateKey)) {
				throw new IllegalStateException("Issuer key '" + alias + "' must be an EC P-256 key (ES256)");
			}
			Certificate[] chain = keyStore.getCertificateChain(alias);
			List<com.nimbusds.jose.util.Base64> x5c = new ArrayList<>();
			for (Certificate certificate : chain) {
				x5c.add(com.nimbusds.jose.util.Base64.encode(certificate.getEncoded()));
			}
			String issuer = EsignetConfigManager.getProperty("walletIssuer", "https://wallet-test-issuer.local");
			ECKey holder = new ECKeyGenerator(Curve.P_256).generate();
			return new WalletSimulator(privateKey, x5c, issuer, holder);
		} catch (RuntimeException e) {
			throw e;
		} catch (Exception e) {
			throw new IllegalStateException("Could not set up the wallet simulator: " + e.getMessage(), e);
		}
	}

	private static InputStream openResource(String path) throws IOException {
		Path file = Paths.get(path);
		if (Files.isRegularFile(file)) {
			return Files.newInputStream(file);
		}
		String resource = path.startsWith("classpath:") ? path.substring("classpath:".length()) : path;
		InputStream stream = WalletSimulator.class.getClassLoader().getResourceAsStream(resource);
		if (stream == null) {
			throw new FileNotFoundException("Wallet issuer keystore not found as a file or on the classpath: " + path);
		}
		return stream;
	}

	private static String resolveKeyAlias(KeyStore keyStore, String configuredAlias) throws Exception {
		if (configuredAlias != null && !configuredAlias.isBlank()) {
			return configuredAlias.trim();
		}
		Enumeration<String> aliases = keyStore.aliases();
		while (aliases.hasMoreElements()) {
			String alias = aliases.nextElement();
			if (keyStore.isKeyEntry(alias)) {
				return alias;
			}
		}
		throw new IllegalStateException("Wallet issuer keystore has no private key entry");
	}

	// ----------------------------------------------- reading the desktop UI

	/** Starts recording the flow/execute responses the UI receives. Call before clicking the wallet option. */
	public static void installFlowCapture(WebDriver driver) {
		((JavascriptExecutor) driver).executeScript("if (!window.__walletFlowCaptureInstalled) {"
				+ "  window.__walletFlowCaptureInstalled = true;"
				+ "  window.__walletFlowCaptures = [];"
				+ "  window.__walletFlowCaptureTimes = [];"
				+ "  const keep = (text) => {"
				+ "    window.__walletFlowCaptures.push(text);"
				+ "    window.__walletFlowCaptureTimes.push(Date.now());"
				+ "  };"
				+ "  const origFetch = window.fetch;"
				+ "  window.fetch = function(...args) {"
				+ "    const url = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url);"
				+ "    return origFetch.apply(this, args).then(response => {"
				+ "      if (url && url.includes('flow/execute')) { response.clone().text().then(keep); }"
				+ "      return response;"
				+ "    });"
				+ "  };"
				+ "  const origOpen = XMLHttpRequest.prototype.open;"
				+ "  const origSend = XMLHttpRequest.prototype.send;"
				+ "  XMLHttpRequest.prototype.open = function(method, url) {"
				+ "    this.__walletFlowUrl = url;"
				+ "    return origOpen.apply(this, arguments);"
				+ "  };"
				+ "  XMLHttpRequest.prototype.send = function() {"
				+ "    this.addEventListener('load', function() {"
				+ "      if (this.__walletFlowUrl && String(this.__walletFlowUrl).includes('flow/execute')) {"
				+ "        keep(this.responseText);"
				+ "      }"
				+ "    });"
				+ "    return origSend.apply(this, arguments);"
				+ "  };"
				+ "}"
				+ "window.__walletFlowCaptures = [];"
				+ "window.__walletFlowCaptureTimes = [];");
	}

	/**
	 * Browser clock times (epoch millis) at which each flow/execute response arrived since the capture was
	 * installed. The desktop polls this endpoint while it waits, so the gaps show the polling rate.
	 */
	public static List<Long> flowCallTimestamps(WebDriver driver) {
		Object raw = ((JavascriptExecutor) driver).executeScript("return window.__walletFlowCaptureTimes || [];");
		List<Long> times = new ArrayList<>();
		if (raw instanceof List<?> list) {
			for (Object item : list) {
				if (item instanceof Number number) {
					times.add(number.longValue());
				}
			}
		}
		return times;
	}

	/**
	 * Waits for the flow response that carries the wallet deep link. The link follows the standard
	 * OpenID4VP shape ({@code openid4vp://authorize?client_id=...&request_uri=...}); a plain
	 * {@code requestUri} field is accepted as well.
	 */
	public static WalletLink awaitWalletLink(WebDriver driver, Duration timeout) {
		long deadline = System.currentTimeMillis() + timeout.toMillis();
		while (System.currentTimeMillis() < deadline) {
			Object captured = ((JavascriptExecutor) driver)
					.executeScript("return window.__walletFlowCaptures ? JSON.stringify(window.__walletFlowCaptures) : '[]';");
			WalletLink link = findWalletLink(String.valueOf(captured));
			if (link != null) {
				return link;
			}
			sleep(500);
		}
		throw new IllegalStateException("The UI did not receive a wallet request_uri within " + timeout.toSeconds()
				+ "s. Check the flow/execute response for the wallet link field names.");
	}

	static WalletLink findWalletLink(String capturedBodiesJson) {
		JSONArray bodies;
		try {
			bodies = new JSONArray(capturedBodiesJson);
		} catch (JSONException e) {
			return null;
		}
		for (int i = 0; i < bodies.length(); i++) {
			Object body = bodies.opt(i);
			if (!(body instanceof String text) || text.isBlank()) {
				continue;
			}
			WalletLink link = new WalletLink();
			try {
				scanForWalletLink(new JSONTokener(text).nextValue(), null, link);
			} catch (JSONException e) {
				continue;
			}
			if (link.requestUri != null || link.walletUri != null) {
				return link;
			}
		}
		return null;
	}

	private static void scanForWalletLink(Object node, String key, WalletLink out) {
		if (node instanceof JSONObject object) {
			for (String childKey : object.keySet()) {
				scanForWalletLink(object.opt(childKey), childKey, out);
			}
		} else if (node instanceof JSONArray array) {
			for (int i = 0; i < array.length(); i++) {
				scanForWalletLink(array.opt(i), key, out);
			}
		} else if (node instanceof String text) {
			String lowerKey = key == null ? "" : key.toLowerCase(Locale.ROOT);
			if (text.contains("request_uri=")) {
				out.walletUri = text;
				Map<String, String> params = parseParams(text.substring(text.indexOf('?') + 1));
				out.requestUri = params.get("request_uri");
				out.clientId = params.get("client_id");
			} else if (lowerKey.endsWith("requesturi") && text.startsWith("http") && out.requestUri == null) {
				out.requestUri = text;
			} else if (lowerKey.endsWith("walleturi") && text.startsWith("http") && out.walletUri == null) {
				// Also accept a plain http link published as openid4vpWalletUri, not only an openid4vp:// deep link.
				out.walletUri = text;
			} else if (lowerKey.endsWith("clientid") && out.clientId == null) {
				out.clientId = text;
			}
		}
	}

	// ------------------------------------------------------ wallet protocol

	/** Fetches the signed request object. The wallet may POST (to send wallet_metadata); GET is the fallback. */
	public static RequestObject fetchRequestObject(WalletLink link) throws Exception {
		HttpRequest post = HttpRequest.newBuilder(URI.create(link.requestUri)).timeout(Duration.ofSeconds(30))
				.header("Content-Type", "application/x-www-form-urlencoded")
				.header("Accept", "application/oauth-authz-req+jwt, application/jwt, */*")
				.POST(HttpRequest.BodyPublishers.ofString("")).build();
		HttpResponse<String> response = HTTP.send(post, HttpResponse.BodyHandlers.ofString());
		if (response.statusCode() == 404 || response.statusCode() == 405) {
			LOGGER.info("POST to request_uri returned " + response.statusCode() + ", retrying with GET");
			HttpRequest get = HttpRequest.newBuilder(URI.create(link.requestUri)).timeout(Duration.ofSeconds(30))
					.header("Accept", "application/oauth-authz-req+jwt, application/jwt, */*").GET().build();
			response = HTTP.send(get, HttpResponse.BodyHandlers.ofString());
		}
		if (response.statusCode() / 100 != 2) {
			throw new IllegalStateException(
					"Request object fetch failed: HTTP " + response.statusCode() + " " + response.body());
		}
		RequestObject request = parseRequestObject(response.body().trim());
		if (request.state == null || request.state.isBlank()) {
			request.state = parseParams(URI.create(link.requestUri).getRawQuery()).get("state");
		}
		return request;
	}

	/** Decodes the request object payload. The signature is not verified, as a wallet trusts its transport. */
	public static RequestObject parseRequestObject(String jar) {
		String[] parts = jar.split("\\.");
		if (parts.length != 3) {
			throw new IllegalStateException("Request object is not a compact JWT (" + parts.length + " segments): "
					+ abbreviate(jar));
		}
		JSONObject claims = new JSONObject(new String(Base64.getUrlDecoder().decode(parts[1]), StandardCharsets.UTF_8));

		RequestObject request = new RequestObject();
		request.clientId = claims.optString("client_id", null);
		request.nonce = claims.optString("nonce", null);
		request.state = claims.optString("state", null);
		request.responseUri = claims.optString("response_uri", null);
		request.responseMode = claims.optString("response_mode", "direct_post");
		request.dcqlQuery = claims.optJSONObject("dcql_query");

		JSONArray credentials = request.dcqlQuery == null ? null : request.dcqlQuery.optJSONArray("credentials");
		if (credentials != null && credentials.length() > 0) {
			JSONObject credential = credentials.getJSONObject(0);
			request.credentialId = credential.optString("id", null);
			request.credentialFormat = credential.optString("format", null);
			JSONObject meta = credential.optJSONObject("meta");
			JSONArray vctValues = meta == null ? null : meta.optJSONArray("vct_values");
			if (vctValues != null && vctValues.length() > 0) {
				request.vct = vctValues.optString(0, null);
			}
		}

		JSONObject clientMetadata = claims.optJSONObject("client_metadata");
		if (clientMetadata != null) {
			request.clientName = clientMetadata.optString("client_name", null);
			JSONArray encValues = clientMetadata.optJSONArray("encrypted_response_enc_values_supported");
			if (encValues != null && encValues.length() > 0) {
				request.encryptionMethod = encValues.optString(0, request.encryptionMethod);
			}
			JSONObject jwks = clientMetadata.optJSONObject("jwks");
			JSONArray keys = jwks == null ? null : jwks.optJSONArray("keys");
			if (keys != null && keys.length() > 0) {
				request.encryptionJwk = keys.getJSONObject(0);
			}
		}
		return request;
	}

	/**
	 * Builds the SD-JWT VC presentation: an issuer-signed credential holding the claims as selective
	 * disclosures and bound to the holder key (cnf), followed by a KB-JWT over the request nonce and client_id.
	 */
	public String buildPresentation(RequestObject request, Map<String, Object> claims) throws Exception {
		return buildPresentation(request, claims, new PresentationOptions());
	}

	/** Same as above, but {@code options} can break the credential on purpose (see {@link PresentationOptions}). */
	public String buildPresentation(RequestObject request, Map<String, Object> claims, PresentationOptions options)
			throws Exception {
		if (request.credentialFormat != null && !SUPPORTED_FORMATS.contains(request.credentialFormat)) {
			throw new UnsupportedOperationException("Wallet simulator builds SD-JWT VC only, but the request asks for '"
					+ request.credentialFormat + "'");
		}
		String vct = options.vct != null ? options.vct : request.vct;
		if (vct == null || vct.isBlank()) {
			vct = EsignetConfigManager.getProperty("walletCredentialType", "");
		}
		long now = Instant.now().getEpochSecond();

		// The digests are always computed on the claim as it was signed. A tampered claim is only changed in
		// the disclosure that is handed over, so its digest no longer matches the signed credential.
		List<String> disclosures = new ArrayList<>();
		List<String> digests = new ArrayList<>();
		boolean first = true;
		for (Map.Entry<String, Object> claim : claims.entrySet()) {
			byte[] salt = new byte[16];
			RANDOM.nextBytes(salt);
			String encodedSalt = base64Url(salt);
			String signed = encodeDisclosure(encodedSalt, claim.getKey(), claim.getValue());
			digests.add(base64Url(sha256(signed.getBytes(StandardCharsets.US_ASCII))));
			if (options.tamperClaim && first) {
				disclosures.add(encodeDisclosure(encodedSalt, claim.getKey(), claim.getValue() + "-tampered"));
			} else {
				disclosures.add(signed);
			}
			first = false;
		}
		Collections.sort(digests);

		String issuerName = issuer;
		JWSSigner issuerSigner;
		JWSHeader.Builder issuerHeaderBuilder = new JWSHeader.Builder(JWSAlgorithm.ES256)
				.type(new JOSEObjectType("dc+sd-jwt"));
		if (options.untrustedIssuer) {
			issuerName = "https://untrusted-issuer.invalid";
			issuerSigner = new ECDSASigner(new ECKeyGenerator(Curve.P_256).generate());
		} else {
			issuerSigner = new ECDSASigner((ECPrivateKey) issuerKey);
			if (!issuerCertChain.isEmpty()) {
				issuerHeaderBuilder.x509CertChain(issuerCertChain);
			}
		}

		JSONObject payload = new JSONObject().put("iss", issuerName).put("vct", vct).put("iat", now)
				.put("exp", now + options.validForSeconds)
				.put("cnf", new JSONObject().put("jwk", new JSONObject(holderKey.toPublicJWK().toJSONObject())))
				.put("_sd", new JSONArray(digests)).put("_sd_alg", "sha-256");
		String issuerJwt = sign(issuerHeaderBuilder.build(), payload, issuerSigner);

		StringBuilder combined = new StringBuilder(issuerJwt);
		for (String disclosure : disclosures) {
			combined.append('~').append(disclosure);
		}
		combined.append('~');

		JSONObject kbPayload = new JSONObject().put("aud", request.clientId).put("nonce", request.nonce)
				.put("iat", now)
				.put("sd_hash", base64Url(sha256(combined.toString().getBytes(StandardCharsets.US_ASCII))));
		JWSHeader kbHeader = new JWSHeader.Builder(JWSAlgorithm.ES256).type(new JOSEObjectType("kb+jwt")).build();
		String kbJwt = sign(kbHeader, kbPayload, new ECDSASigner(holderKey));
		return combined + kbJwt;
	}

	/** Posts the presentation to the response_uri and returns the redirect_uri the wallet is sent to. */
	public SubmitResult submitResponse(RequestObject request, String presentation) throws Exception {
		return postForm(request, responseForm(request, presentation));
	}

	/**
	 * Tells eSignet the wallet user did not share, for example {@code access_denied} when the user declines.
	 * The error travels the way a presentation does: encrypted when the request asked for direct_post.jwt.
	 */
	public static SubmitResult submitError(RequestObject request, String error, String description) throws Exception {
		return postForm(request, errorForm(request, error, description));
	}

	/** The form fields the wallet posts with a presentation. */
	static Map<String, String> responseForm(RequestObject request, String presentation) throws Exception {
		JSONObject vpToken = new JSONObject().put(request.credentialId, new JSONArray().put(presentation));
		return formFor(request, new JSONObject().put("state", request.state).put("vp_token", vpToken));
	}

	/** The form fields the wallet posts when it reports an error instead of a presentation. */
	static Map<String, String> errorForm(RequestObject request, String error, String description) throws Exception {
		JSONObject fields = new JSONObject().put("state", request.state).put("error", error);
		if (description != null && !description.isBlank()) {
			fields.put("error_description", description);
		}
		return formFor(request, fields);
	}

	/** Plain form fields for direct_post, or one encrypted {@code response} field for direct_post.jwt. */
	private static Map<String, String> formFor(RequestObject request, JSONObject fields) throws Exception {
		Map<String, String> form = new LinkedHashMap<>();
		if ("direct_post.jwt".equalsIgnoreCase(request.responseMode)) {
			form.put("response", encryptResponse(request, fields));
		} else {
			for (String key : fields.keySet()) {
				form.put(key, String.valueOf(fields.get(key)));
			}
		}
		return form;
	}

	private static SubmitResult postForm(RequestObject request, Map<String, String> form) throws Exception {
		HttpRequest post = HttpRequest.newBuilder(URI.create(request.responseUri)).timeout(Duration.ofSeconds(30))
				.header("Content-Type", "application/x-www-form-urlencoded").header("Accept", "application/json")
				.POST(HttpRequest.BodyPublishers.ofString(formEncode(form))).build();
		HttpResponse<String> response = HTTP.send(post, HttpResponse.BodyHandlers.ofString());

		SubmitResult result = new SubmitResult();
		result.statusCode = response.statusCode();
		result.body = response.body();
		try {
			result.redirectUri = new JSONObject(response.body()).optString("redirect_uri", null);
		} catch (JSONException e) {
			LOGGER.warn("Response endpoint did not return JSON: " + abbreviate(response.body()));
		}
		return result;
	}

	static String encryptResponse(RequestObject request, JSONObject plaintext) throws Exception {
		if (request.encryptionJwk == null) {
			throw new IllegalStateException("Request asked for direct_post.jwt but carries no encryption key "
					+ "(client_metadata.jwks)");
		}
		ECKey verifierKey = ECKey.parse(request.encryptionJwk.toString());
		JWEHeader.Builder header = new JWEHeader.Builder(JWEAlgorithm.ECDH_ES,
				EncryptionMethod.parse(request.encryptionMethod));
		if (verifierKey.getKeyID() != null) {
			header.keyID(verifierKey.getKeyID());
		}
		JWEObject jwe = new JWEObject(header.build(), new Payload(plaintext.toString()));
		jwe.encrypt(new ECDHEncrypter(verifierKey.toECPublicKey()));
		return jwe.serialize();
	}

	/** Reads response_code from the redirect_uri fragment (or query as a fallback). */
	public static String extractResponseCode(String redirectUri) {
		URI uri = URI.create(redirectUri);
		String code = parseParams(uri.getRawFragment()).get("response_code");
		if (code == null) {
			code = parseParams(uri.getRawQuery()).get("response_code");
		}
		return code;
	}

	/**
	 * What the phone browser does on the user-code page: exchange the response_code for the one-time user
	 * code. A separate HTTP call (no browser cookies) also mirrors a different device.
	 */
	public static String exchangeUserCode(String redirectUri, String responseCode, String state) throws Exception {
		URI redirect = URI.create(redirectUri);
		String origin = redirect.getScheme() + "://" + redirect.getRawAuthority();
		String endpoint = EsignetConfigManager.getProperty("walletResponseCodeEndpoint", "/openid4vp/response-code");
		HttpRequest post = HttpRequest.newBuilder(URI.create(origin + endpoint)).timeout(Duration.ofSeconds(30))
				.header("Content-Type", "application/json").header("Accept", "application/json")
				.POST(HttpRequest.BodyPublishers.ofString(new JSONObject()
						.put("response_code", responseCode).put("state", state).toString()))
				.build();
		HttpResponse<String> response = HTTP.send(post, HttpResponse.BodyHandlers.ofString());
		if (response.statusCode() / 100 != 2) {
			throw new IllegalStateException(
					"user-code exchange failed: HTTP " + response.statusCode() + " " + response.body());
		}
		JSONObject body = new JSONObject(response.body());
		String userCode = body.optString("user_code", body.optString("userCode", null));
		if (userCode == null || userCode.isBlank()) {
			throw new IllegalStateException("user-code response has no user_code: " + abbreviate(response.body()));
		}
		return userCode;
	}

	// -------------------------------------------------------------- helpers

	/** One SD-JWT disclosure: base64url of the JSON array [salt, claim name, claim value]. */
	private static String encodeDisclosure(String salt, String name, Object value) {
		JSONArray disclosure = new JSONArray().put(salt).put(name).put(value);
		return base64Url(disclosure.toString().getBytes(StandardCharsets.UTF_8));
	}

	private static String sign(JWSHeader header, JSONObject payload, JWSSigner signer) throws Exception {
		JWSObject jws = new JWSObject(header, new Payload(payload.toString()));
		jws.sign(signer);
		return jws.serialize();
	}

	private static byte[] sha256(byte[] input) throws Exception {
		return MessageDigest.getInstance("SHA-256").digest(input);
	}

	private static String base64Url(byte[] bytes) {
		return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
	}

	private static String formEncode(Map<String, String> form) {
		List<String> pairs = new ArrayList<>();
		for (Map.Entry<String, String> entry : form.entrySet()) {
			pairs.add(URLEncoder.encode(entry.getKey(), StandardCharsets.UTF_8) + "="
					+ URLEncoder.encode(entry.getValue(), StandardCharsets.UTF_8));
		}
		return String.join("&", pairs);
	}

	private static Map<String, String> parseParams(String query) {
		Map<String, String> params = new LinkedHashMap<>();
		if (query == null || query.isBlank()) {
			return params;
		}
		for (String pair : query.split("&")) {
			String[] keyValue = pair.split("=", 2);
			if (keyValue.length == 2) {
				params.put(URLDecoder.decode(keyValue[0], StandardCharsets.UTF_8),
						URLDecoder.decode(keyValue[1], StandardCharsets.UTF_8));
			}
		}
		return params;
	}

	private static String abbreviate(String text) {
		return text == null || text.length() <= 300 ? text : text.substring(0, 300) + "...";
	}

	private static void sleep(long millis) {
		try {
			Thread.sleep(millis);
		} catch (InterruptedException e) {
			Thread.currentThread().interrupt();
			throw new IllegalStateException("Interrupted while waiting for the wallet link", e);
		}
	}
}
