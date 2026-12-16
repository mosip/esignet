package utils;

import java.util.concurrent.atomic.AtomicInteger;

import org.testng.ITestResult;
import org.testng.internal.IResultListener;

/**
 * Counts TestNG results so the process can exit non-zero when a UI scenario fails.
 *
 * <p>Only results of the scenario class decide the outcome. The suites that provision clients and
 * identities run through the same TestNG calls, but the scenarios that need that data skip
 * themselves when it is missing, so a provisioning failure is counted separately and only warned about.
 *
 * <p>Counters are atomic because scenarios can run on several data-provider threads.
 */
public class ScenarioResultListener implements IResultListener {

	private final Class<?> scenarioClass;
	private final AtomicInteger passed = new AtomicInteger();
	private final AtomicInteger failed = new AtomicInteger();
	private final AtomicInteger setupFailed = new AtomicInteger();

	public ScenarioResultListener(Class<?> scenarioClass) {
		this.scenarioClass = scenarioClass;
	}

	@Override
	public void onTestSuccess(ITestResult result) {
		if (isScenario(result)) {
			passed.incrementAndGet();
		}
	}

	@Override
	public void onTestFailure(ITestResult result) {
		countFailure(result);
	}

	@Override
	public void onTestFailedButWithinSuccessPercentage(ITestResult result) {
		countFailure(result);
	}

	@Override
	public void onConfigurationFailure(ITestResult result) {
		countFailure(result);
	}

	private void countFailure(ITestResult result) {
		(isScenario(result) ? failed : setupFailed).incrementAndGet();
	}

	private boolean isScenario(ITestResult result) {
		return scenarioClass.isAssignableFrom(result.getTestClass().getRealClass());
	}

	public int getFailedCount() {
		return failed.get();
	}

	public int getSetupFailedCount() {
		return setupFailed.get();
	}

	/**
	 * False when a scenario failed, and also when none passed or failed: TestNG reports a broken
	 * data provider or setup as skips, which must not look like a successful run.
	 */
	public boolean isSuccessful() {
		return failed.get() == 0 && passed.get() > 0;
	}
}
