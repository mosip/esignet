package utils;

import java.io.FileNotFoundException;
import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.InvalidPathException;
import java.nio.file.Paths;
import java.util.HashMap;
import java.util.Map;
import java.util.Properties;

import org.apache.log4j.Level;
import org.apache.log4j.Logger;

import io.mosip.testrig.apirig.utils.ConfigManager;

public class EsignetConfigManager extends io.mosip.testrig.apirig.utils.ConfigManager {

	private static final Logger LOGGER = Logger.getLogger(EsignetConfigManager.class);

	/**
	 * The config.override file was given but could not be used. Unlike the other settings problems, this stops the
	 * start-up: running the suite with a different configuration than the one asked for would hide the mistake.
	 */
	private static final class OverrideFileException extends RuntimeException {
		private static final long serialVersionUID = 1L;

		OverrideFileException(String message, Throwable cause) {
			super(message, cause);
		}
	}

	public static void init() {
		Logger configManagerLogger = Logger.getLogger(ConfigManager.class);
		configManagerLogger.setLevel(Level.WARN);

		Map<String, Object> moduleSpecificPropertiesMap = new HashMap<>();

		try {
			Properties configProps = new Properties();
			try (InputStream inputStream = EsignetConfigManager.class.getClassLoader()
					.getResourceAsStream("config.properties")) {
				if (inputStream == null) {
					LOGGER.error("config.properties resource not found in classpath");
					throw new FileNotFoundException("config.properties not found");
				}
				configProps.load(inputStream);
				LOGGER.info("Config properties loaded successfully.");
			} catch (IOException e) {
				LOGGER.error("Failed to load config.properties", e);
				throw new RuntimeException("Failed to load config.properties file", e);
			}

			// Optional local overrides: -Dconfig.override=<path to a .properties file> is layered on top of the
			// baked config.properties, so a local run needs no edit of the shared file and no rebuild.
			String overrideFile = System.getProperty("config.override");
			if (overrideFile != null && !overrideFile.isBlank()) {
				Properties overrides = new Properties();
				try (InputStream in = Files.newInputStream(Paths.get(overrideFile.trim()))) {
					overrides.load(in);
				} catch (IOException | InvalidPathException e) {
					throw new OverrideFileException("Could not read the config.override file '" + overrideFile + "'", e);
				}
				configProps.putAll(overrides);
				LOGGER.info("Applied " + overrides.size() + " settings from config.override=" + overrideFile.trim());
			}

			for (String key : configProps.stringPropertyNames()) {
				moduleSpecificPropertiesMap.put(key, configProps.getProperty(key));
			}

			// JVM -D from Docker entrypoint / IDE / Rancher JAVA_EXTRA_OPTS wins over classpath defaults.
			overlaySystemProperty(moduleSpecificPropertiesMap, "runOnBrowserStack");
			overlaySystemProperty(moduleSpecificPropertiesMap, "headless");
			overlaySystemProperty(moduleSpecificPropertiesMap, "runDocker");
			overlaySystemProperty(moduleSpecificPropertiesMap, "pluginToExecute");
			overlaySystemProperty(moduleSpecificPropertiesMap, "sunbirdAuthenticatorActive");
			overlaySystemProperty(moduleSpecificPropertiesMap, "esignetActuatorEnabled");
			overlaySystemProperty(moduleSpecificPropertiesMap, "mdsP12Path");
			overlaySystemProperty(moduleSpecificPropertiesMap, "idaFirCertificate");
			overlaySystemProperty(moduleSpecificPropertiesMap, "featureFilesToExecute");
			overlaySystemProperty(moduleSpecificPropertiesMap, "walletLoginEnabled");
			overlaySystemProperty(moduleSpecificPropertiesMap, "runPendingWalletScenarios");
			overlaySystemProperty(moduleSpecificPropertiesMap, "runKnownGapScenarios");
		} catch (OverrideFileException e) {
			throw e;
		} catch (Exception e) {
			LOGGER.error(e.getMessage());
		}

		if (System.getProperty("env.endpoint") == null) {
			System.setProperty("env.endpoint", "");
		}

		init(moduleSpecificPropertiesMap);
	}

	private static void overlaySystemProperty(Map<String, Object> target, String key) {
		String fromSys = System.getProperty(key);
		if (fromSys != null && !fromSys.isBlank()) {
			target.put(key, fromSys.trim());
			LOGGER.info("Using -D" + key + "=" + fromSys.trim() + " (overrides config.properties)");
		}
	}

	public static String getProperty(String key, String defaultValue) {
		String value = propertiesMap.get(key) == null ? "" : propertiesMap.get(key).toString();
		return (value != null && !value.trim().isEmpty()) ? value : defaultValue;
	}

	public static void setRuntimeProperty(String key, String value) {
		propertiesMap.put(key, value);
	}

	public static int getTimeout() {
		try {
			return Integer.parseInt(getProperty("explicitWaitTimeout", "10"));
		} catch (NumberFormatException e) {
			LOGGER.error("Invalid explicitWaitTimeout value in config.properties. Using default 10 seconds.");
			return 10;
		}
	}

	public static String getSignupUrl() {
		return getProperty("signupUrl", "");
	}

	/**
	 * Runtime {@code -DrunDocker} / {@code RUN_DOCKER} wins over config.properties.
	 * Testriq images bake {@code runDocker=no} for local IDE runs; if that value is
	 * preferred over the container env, WebDriverManager fetches a ChromeDriver that
	 * does not match the image browser and every scenario dies at session start.
	 */
	public static String getDocker() {
		String fromSys = System.getProperty("runDocker", "");
		if (fromSys != null && !fromSys.isBlank()) {
			return fromSys;
		}
		String fromEnv = System.getenv("RUN_DOCKER");
		if (fromEnv != null && !fromEnv.isBlank()) {
			return fromEnv;
		}
		return getProperty("runDocker", "");
	}

	public static boolean isDockerRuntime() {
		if ("yes".equalsIgnoreCase(getDocker())) {
			return true;
		}
		return new java.io.File("/.dockerenv").exists();
	}
}
