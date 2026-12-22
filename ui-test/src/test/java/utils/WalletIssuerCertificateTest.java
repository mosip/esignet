package utils;

import java.io.FileInputStream;
import java.io.InputStream;
import java.net.URI;
import java.security.KeyStore;
import java.security.cert.X509Certificate;
import java.util.Collection;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.Properties;

import org.testng.Assert;
import org.testng.annotations.BeforeClass;
import org.testng.annotations.Test;

/**
 * Checks the bundled test issuer keystore against the rules of eSignet's real SD-JWT VC verifier, offline. The verifier
 * only accepts a credential whose {@code iss} names its issuer certificate: a {@code dns:<name>} issuer must match a DNS
 * name of the certificate, any other issuer must equal a URI name of the certificate. A mismatch is answered with
 * HTTP 400 ("iss is not bound to the issuer certificate"), which is what the wallet scenarios would show.
 *
 * Runs from the module folder (surefire's working directory), reading the files the jar is built from.
 */
public class WalletIssuerCertificateTest {

	private static final int DNS_NAME = 2;
	private static final int URI_NAME = 6;

	private X509Certificate certificate;
	private String issuer;

	@BeforeClass(alwaysRun = true)
	public void setUp() throws Exception {
		Properties config = new Properties();
		try (InputStream in = new FileInputStream("src/main/resources/config.properties")) {
			config.load(in);
		}
		issuer = config.getProperty("walletIssuer", "").trim();
		String password = config.getProperty("walletIssuerKeystorePassword", "").trim();
		String alias = config.getProperty("walletIssuerKeyAlias", "").trim();
		String path = config.getProperty("walletIssuerKeystorePath", "").trim();
		Assert.assertFalse(path.isEmpty(), "walletIssuerKeystorePath has no default in config.properties");

		KeyStore keyStore = KeyStore.getInstance("PKCS12");
		try (InputStream in = new FileInputStream(path)) {
			keyStore.load(in, password.toCharArray());
		}
		certificate = (X509Certificate) keyStore.getCertificate(alias);
		Assert.assertNotNull(certificate, "No certificate under alias '" + alias + "' in " + path);
	}

	@Test
	public void defaultIssuerNameIsBoundToTheBundledIssuerCertificate() throws Exception {
		Assert.assertTrue(isBoundToCertificate(issuer, certificate), "walletIssuer '" + issuer
				+ "' does not name the bundled issuer certificate (DNS names " + names(DNS_NAME) + ", URI names "
				+ names(URI_NAME) + "): eSignet's verifier would reject every credential");
	}

	@Test
	public void bindingRuleMatchesTheVerifiersRule() {
		// dns: issuers are matched against DNS names, ignoring case and a trailing dot
		Assert.assertTrue(isBoundToCertificate("dns:wallet-test-issuer.local", certificate));
		Assert.assertTrue(isBoundToCertificate("dns:Wallet-Test-Issuer.LOCAL.", certificate));
		// any other issuer must equal a URI name; this certificate has none, so a https issuer is refused
		Assert.assertFalse(isBoundToCertificate("https://wallet-test-issuer.local", certificate));
		Assert.assertFalse(isBoundToCertificate("dns:other.local", certificate));
	}

	@Test
	public void bundledIssuerCertificateIsValidForALongTime() {
		long thirtyDays = 30L * 24 * 60 * 60 * 1000;
		Assert.assertTrue(certificate.getNotAfter().after(new Date(System.currentTimeMillis() + thirtyDays)),
				"The bundled issuer certificate expires within 30 days (" + certificate.getNotAfter()
						+ "): make a new test keystore");
		Assert.assertEquals(certificate.getPublicKey().getAlgorithm(), "EC", "The issuer key must be an EC key");
	}

	/** The rule of the verifier's issuerBoundToCertificate (internal/vc/verifier/sdjwt_verifier.go). */
	private static boolean isBoundToCertificate(String iss, X509Certificate cert) {
		String dnsName = dnsUriName(iss);
		try {
			if (dnsName != null) {
				for (String name : names(cert, DNS_NAME)) {
					if (name.replaceAll("\\.$", "").equalsIgnoreCase(dnsName)) {
						return true;
					}
				}
				return false;
			}
			return names(cert, URI_NAME).contains(iss);
		} catch (Exception e) {
			throw new IllegalStateException(e);
		}
	}

	/** The DNS name of a dns URI (RFC 4501), "dns:name" or "dns://authority/name", or null when iss is not one. */
	private static String dnsUriName(String iss) {
		URI uri = URI.create(iss);
		if (!"dns".equals(uri.getScheme())) {
			return null;
		}
		String name = uri.getRawSchemeSpecificPart();
		if (name.startsWith("//")) {
			int slash = name.indexOf('/', 2);
			name = slash < 0 ? "" : name.substring(slash + 1);
		}
		name = name.replaceAll("\\.$", "");
		return name.isEmpty() ? null : name.toLowerCase(Locale.ROOT);
	}

	private List<String> names(int type) {
		try {
			return names(certificate, type);
		} catch (Exception e) {
			throw new IllegalStateException(e);
		}
	}

	private static List<String> names(X509Certificate cert, int type) throws Exception {
		Collection<List<?>> alternativeNames = cert.getSubjectAlternativeNames();
		List<String> found = new java.util.ArrayList<>();
		if (alternativeNames != null) {
			for (List<?> entry : alternativeNames) {
				if (((Integer) entry.get(0)) == type) {
					found.add(String.valueOf(entry.get(1)));
				}
			}
		}
		return found;
	}
}
