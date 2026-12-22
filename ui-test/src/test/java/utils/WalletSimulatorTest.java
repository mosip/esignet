package utils;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Base64;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.json.JSONArray;
import org.json.JSONObject;
import org.testng.Assert;
import org.testng.annotations.BeforeClass;
import org.testng.annotations.Test;

import com.nimbusds.jose.JWEObject;
import com.nimbusds.jose.JWSObject;
import com.nimbusds.jose.crypto.ECDHDecrypter;
import com.nimbusds.jose.crypto.ECDSAVerifier;
import com.nimbusds.jose.jwk.Curve;
import com.nimbusds.jose.jwk.ECKey;
import com.nimbusds.jose.jwk.gen.ECKeyGenerator;

import utils.WalletSimulator.PresentationOptions;
import utils.WalletSimulator.RequestObject;

/**
 * Offline checks of the wallet simulator. They verify what the wallet builds the way a real verifier would
 * (signatures, digests, decryption), so mistakes show up here and not as a confusing failure against a
 * deployed eSignet. No server, browser or config.properties is needed.
 */
public class WalletSimulatorTest {

	private ECKey issuerKey;
	private WalletSimulator wallet;
	private Map<String, Object> claims;

	@BeforeClass(alwaysRun = true)
	public void setUp() throws Exception {
		issuerKey = new ECKeyGenerator(Curve.P_256).keyID("test-issuer").generate();
		wallet = WalletSimulator.create(issuerKey.toECPrivateKey(), null, "https://issuer.test");
		claims = new LinkedHashMap<>();
		claims.put("individual_id", "1234567890");
		claims.put("name", "Test User");
	}

	// ------------------------------------------------------- the presentation

	@Test
	public void validPresentationVerifiesTheWayARealVerifierWould() throws Exception {
		RequestObject request = request();
		Parsed parsed = parse(wallet.buildPresentation(request, claims));

		// 1. Signed by the issuer key, with the expected claims
		Assert.assertTrue(isSignedBy(parsed.issuerJwt, issuerKey), "issuer signature does not verify");
		JSONObject credential = payloadOf(parsed.issuerJwt);
		Assert.assertEquals(credential.getString("iss"), "https://issuer.test");
		Assert.assertEquals(credential.getString("vct"), "TestCredential");
		Assert.assertEquals(credential.getString("_sd_alg"), "sha-256");
		Assert.assertTrue(credential.getLong("exp") > credential.getLong("iat"), "credential should not be expired");

		// 2. Every disclosure matches a signed digest and carries the claim it was built from
		Set<String> signedDigests = digestsOf(credential);
		Assert.assertEquals(parsed.disclosures.size(), claims.size());
		Set<String> names = new HashSet<>();
		for (String disclosure : parsed.disclosures) {
			Assert.assertTrue(signedDigests.contains(digest(disclosure)), "disclosure digest is not in _sd");
			JSONArray decoded = new JSONArray(
					new String(Base64.getUrlDecoder().decode(disclosure), StandardCharsets.UTF_8));
			names.add(decoded.getString(1));
			Assert.assertEquals(decoded.get(2), claims.get(decoded.getString(1)));
		}
		Assert.assertEquals(names, claims.keySet());

		// 3. The key binding JWT is signed by the holder key named in cnf, over this request
		ECKey holder = ECKey.parse(credential.getJSONObject("cnf").getJSONObject("jwk").toString());
		Assert.assertTrue(isSignedBy(parsed.kbJwt, holder), "key binding signature does not verify");
		JWSObject kb = JWSObject.parse(parsed.kbJwt);
		Assert.assertEquals(kb.getHeader().getType().getType(), "kb+jwt");
		JSONObject kbPayload = payloadOf(parsed.kbJwt);
		Assert.assertEquals(kbPayload.getString("aud"), request.clientId);
		Assert.assertEquals(kbPayload.getString("nonce"), request.nonce);
		Assert.assertEquals(kbPayload.getString("sd_hash"), digest(parsed.signedPart));
	}

	@Test
	public void changedClaimNoLongerMatchesTheDigestThatWasSigned() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.tamperClaim = true;
		Parsed parsed = parse(wallet.buildPresentation(request(), claims, options));

		Assert.assertTrue(isSignedBy(parsed.issuerJwt, issuerKey), "the credential itself should still be signed");
		Set<String> signedDigests = digestsOf(payloadOf(parsed.issuerJwt));
		int unmatched = 0;
		for (String disclosure : parsed.disclosures) {
			if (!signedDigests.contains(digest(disclosure))) {
				unmatched++;
			}
		}
		Assert.assertEquals(unmatched, 1, "exactly the changed claim should fail its digest check");
	}

	@Test
	public void untrustedIssuerIsNotSignedByTheTrustedKey() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.untrustedIssuer = true;
		Parsed parsed = parse(wallet.buildPresentation(request(), claims, options));

		Assert.assertFalse(isSignedBy(parsed.issuerJwt, issuerKey), "must not verify with the trusted issuer key");
		Assert.assertNotEquals(payloadOf(parsed.issuerJwt).getString("iss"), "https://issuer.test");
	}

	@Test
	public void expiredCredentialHasAnExpiryInThePast() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.validForSeconds = -60;
		JSONObject credential = payloadOf(parse(wallet.buildPresentation(request(), claims, options)).issuerJwt);

		Assert.assertTrue(credential.getLong("exp") < credential.getLong("iat"));
	}

	@Test
	public void credentialTypeCanBeReplaced() throws Exception {
		PresentationOptions options = new PresentationOptions();
		options.vct = "SomethingElse";
		JSONObject credential = payloadOf(parse(wallet.buildPresentation(request(), claims, options)).issuerJwt);

		Assert.assertEquals(credential.getString("vct"), "SomethingElse");
	}

	// --------------------------------------------------- the response forms

	@Test
	public void plainResponseCarriesStateAndVpToken() throws Exception {
		Map<String, String> form = WalletSimulator.responseForm(request(), "the-presentation");

		Assert.assertEquals(form.get("state"), "state-456");
		JSONObject vpToken = new JSONObject(form.get("vp_token"));
		Assert.assertEquals(vpToken.getJSONArray("cred1").getString(0), "the-presentation");
	}

	@Test
	public void encryptedResponseCanBeDecryptedByTheVerifier() throws Exception {
		ECKey verifierKey = new ECKeyGenerator(Curve.P_256).keyID("verifier-enc").generate();
		RequestObject request = request();
		request.responseMode = "direct_post.jwt";
		request.encryptionJwk = new JSONObject(verifierKey.toPublicJWK().toJSONObject());

		Map<String, String> form = WalletSimulator.responseForm(request, "the-presentation");

		Assert.assertEquals(form.size(), 1);
		JWEObject jwe = JWEObject.parse(form.get("response"));
		jwe.decrypt(new ECDHDecrypter(verifierKey.toECPrivateKey()));
		JSONObject plain = new JSONObject(jwe.getPayload().toString());
		Assert.assertEquals(plain.getString("state"), "state-456");
		Assert.assertEquals(plain.getJSONObject("vp_token").getJSONArray("cred1").getString(0), "the-presentation");
	}

	@Test
	public void declineIsReportedAsAnErrorWithTheState() throws Exception {
		Map<String, String> form = WalletSimulator.errorForm(request(), "access_denied", "The user declined");

		Assert.assertEquals(form.get("state"), "state-456");
		Assert.assertEquals(form.get("error"), "access_denied");
		Assert.assertEquals(form.get("error_description"), "The user declined");
		Assert.assertFalse(form.containsKey("vp_token"), "an error response must not carry a presentation");
	}

	@Test
	public void encryptedDeclineHidesTheErrorInsideTheResponse() throws Exception {
		ECKey verifierKey = new ECKeyGenerator(Curve.P_256).generate();
		RequestObject request = request();
		request.responseMode = "direct_post.jwt";
		request.encryptionJwk = new JSONObject(verifierKey.toPublicJWK().toJSONObject());

		Map<String, String> form = WalletSimulator.errorForm(request, "access_denied", null);

		Assert.assertEquals(form.size(), 1);
		JWEObject jwe = JWEObject.parse(form.get("response"));
		jwe.decrypt(new ECDHDecrypter(verifierKey.toECPrivateKey()));
		JSONObject plain = new JSONObject(jwe.getPayload().toString());
		Assert.assertEquals(plain.getString("error"), "access_denied");
		Assert.assertEquals(plain.getString("state"), "state-456");
	}

	@Test(expectedExceptions = IllegalStateException.class)
	public void encryptedResponseWithoutAnEncryptionKeyIsRefused() throws Exception {
		RequestObject request = request();
		request.responseMode = "direct_post.jwt";
		request.encryptionJwk = null;

		WalletSimulator.responseForm(request, "the-presentation");
	}

	// ------------------------------------------- reading what eSignet sends

	@Test
	public void requestObjectFieldsAreRead() throws Exception {
		ECKey verifierKey = new ECKeyGenerator(Curve.P_256).keyID("verifier-enc").generate();
		JSONObject credential = new JSONObject().put("id", "cred1").put("format", "dc+sd-jwt").put("meta",
				new JSONObject().put("vct_values", new JSONArray().put("TestCredential")));
		JSONObject payload = new JSONObject().put("client_id", "rp-client").put("nonce", "n1").put("state", "s1")
				.put("response_uri", "https://esignet.test/openid4vp/response").put("response_mode", "direct_post.jwt")
				.put("dcql_query", new JSONObject().put("credentials", new JSONArray().put(credential)))
				.put("client_metadata", new JSONObject().put("client_name", "Test RP")
						.put("encrypted_response_enc_values_supported", new JSONArray().put("A256GCM"))
						.put("jwks", new JSONObject().put("keys",
								new JSONArray().put(new JSONObject(verifierKey.toPublicJWK().toJSONObject())))));
		String jar = base64Url("{\"alg\":\"ES256\"}") + "." + base64Url(payload.toString()) + ".signature";

		RequestObject request = WalletSimulator.parseRequestObject(jar);

		Assert.assertEquals(request.clientId, "rp-client");
		Assert.assertEquals(request.nonce, "n1");
		Assert.assertEquals(request.state, "s1");
		Assert.assertEquals(request.responseUri, "https://esignet.test/openid4vp/response");
		Assert.assertEquals(request.responseMode, "direct_post.jwt");
		Assert.assertEquals(request.credentialId, "cred1");
		Assert.assertEquals(request.credentialFormat, "dc+sd-jwt");
		Assert.assertEquals(request.vct, "TestCredential");
		Assert.assertEquals(request.clientName, "Test RP");
		Assert.assertEquals(request.encryptionMethod, "A256GCM");
		Assert.assertNotNull(request.encryptionJwk);
	}

	@Test
	public void walletLinkIsFoundInAFlowResponseWithTheStandardDeepLink() {
		String deepLink = "openid4vp://authorize?client_id=rp-client&request_uri="
				+ "https%3A%2F%2Fesignet.test%2Fopenid4vp%2Frequest%3Fstate%3Dxyz";
		JSONArray captured = new JSONArray()
				.put(new JSONObject().put("data", new JSONObject().put("qr", deepLink)).toString());

		WalletSimulator.WalletLink link = WalletSimulator.findWalletLink(captured.toString());

		Assert.assertNotNull(link);
		Assert.assertEquals(link.requestUri, "https://esignet.test/openid4vp/request?state=xyz");
		Assert.assertEquals(link.clientId, "rp-client");
	}

	@Test
	public void walletLinkIsFoundByFieldNameWhenThereIsNoDeepLink() {
		JSONArray captured = new JSONArray().put(new JSONObject()
				.put("data", new JSONObject().put("requestUri", "https://esignet.test/r").put("clientId", "c1"))
				.toString());

		WalletSimulator.WalletLink link = WalletSimulator.findWalletLink(captured.toString());

		Assert.assertNotNull(link);
		Assert.assertEquals(link.requestUri, "https://esignet.test/r");
		Assert.assertEquals(link.clientId, "c1");
	}

	@Test
	public void walletLinkIsFoundInAPlainHttpFlowResponse() {
		// A flow response may carry plain http links in additionalData, not an openid4vp:// deep link.
		JSONObject additionalData = new JSONObject()
				.put("openid4vpWalletUri", "http://localhost:8080/wallet/abc-123")
				.put("openid4vpRequestUri", "http://localhost:8080/wallet/abc-123/status")
				.put("openid4vpClientId", "http://localhost:8080").put("openid4vpStatus", "PENDING");
		JSONArray captured = new JSONArray()
				.put(new JSONObject().put("data", new JSONObject().put("additionalData", additionalData)).toString());

		WalletSimulator.WalletLink link = WalletSimulator.findWalletLink(captured.toString());

		Assert.assertNotNull(link);
		Assert.assertEquals(link.walletUri, "http://localhost:8080/wallet/abc-123");
		Assert.assertEquals(link.requestUri, "http://localhost:8080/wallet/abc-123/status");
		Assert.assertEquals(link.clientId, "http://localhost:8080");
	}

	@Test
	public void walletLinkIsFoundWhenOnlyTheWalletUriIsPresent() {
		JSONArray captured = new JSONArray().put(new JSONObject()
				.put("additionalData", new JSONObject().put("openid4vpWalletUri", "http://es.test/wallet/x1"))
				.toString());

		WalletSimulator.WalletLink link = WalletSimulator.findWalletLink(captured.toString());

		Assert.assertNotNull(link);
		Assert.assertEquals(link.walletUri, "http://es.test/wallet/x1");
	}

	@Test
	public void noWalletLinkIsReportedWhenTheResponsesHaveNone() {
		Assert.assertNull(WalletSimulator.findWalletLink("[\"{\\\"a\\\":1}\"]"));
		Assert.assertNull(WalletSimulator.findWalletLink("not json"));
	}

	@Test
	public void responseCodeIsReadFromTheFragmentThenTheQuery() {
		Assert.assertEquals(WalletSimulator.extractResponseCode("https://es.test/page#response_code=abc"), "abc");
		Assert.assertEquals(WalletSimulator.extractResponseCode("https://es.test/page?response_code=def"), "def");
		Assert.assertNull(WalletSimulator.extractResponseCode("https://es.test/page?error=access_denied"));
	}

	// -------------------------------------------------------------- helpers

	private static RequestObject request() {
		RequestObject request = new RequestObject();
		request.clientId = "https://rp.test/client";
		request.nonce = "nonce-123";
		request.state = "state-456";
		request.responseUri = "https://esignet.test/openid4vp/response";
		request.credentialId = "cred1";
		request.credentialFormat = "dc+sd-jwt";
		request.vct = "TestCredential";
		return request;
	}

	/** An SD-JWT presentation split into its parts: issuer JWT, disclosures, key binding JWT. */
	private static final class Parsed {
		String issuerJwt;
		List<String> disclosures;
		String kbJwt;
		/** Everything the key binding JWT hashes: the presentation up to and including the last '~'. */
		String signedPart;
	}

	private static Parsed parse(String presentation) {
		String[] parts = presentation.split("~", -1);
		Parsed parsed = new Parsed();
		parsed.issuerJwt = parts[0];
		parsed.disclosures = List.of(parts).subList(1, parts.length - 1);
		parsed.kbJwt = parts[parts.length - 1];
		parsed.signedPart = presentation.substring(0, presentation.length() - parsed.kbJwt.length());
		return parsed;
	}

	private static boolean isSignedBy(String jwt, ECKey key) throws Exception {
		return JWSObject.parse(jwt).verify(new ECDSAVerifier(key.toECPublicKey()));
	}

	private static JSONObject payloadOf(String jwt) throws Exception {
		return new JSONObject(JWSObject.parse(jwt).getPayload().toString());
	}

	private static Set<String> digestsOf(JSONObject credential) {
		Set<String> digests = new HashSet<>();
		JSONArray sd = credential.getJSONArray("_sd");
		for (int i = 0; i < sd.length(); i++) {
			digests.add(sd.getString(i));
		}
		return digests;
	}

	private static String digest(String text) throws Exception {
		byte[] hash = MessageDigest.getInstance("SHA-256").digest(text.getBytes(StandardCharsets.US_ASCII));
		return Base64.getUrlEncoder().withoutPadding().encodeToString(hash);
	}

	private static String base64Url(String text) {
		return Base64.getUrlEncoder().withoutPadding().encodeToString(text.getBytes(StandardCharsets.UTF_8));
	}
}
