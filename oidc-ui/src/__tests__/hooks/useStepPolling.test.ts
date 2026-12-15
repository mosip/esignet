import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { renderHook } from "@testing-library/react";
import useStepPolling from "../../hooks/useStepPolling";

describe("useStepPolling", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("fires onPoll on every interval while enabled", () => {
    const onPoll = vi.fn();
    renderHook(() => useStepPolling({ enabled: true, intervalMs: 1_000, onPoll }));
    vi.advanceTimersByTime(2_999);
    expect(onPoll).toHaveBeenCalledTimes(2);
    vi.advanceTimersByTime(1);
    expect(onPoll).toHaveBeenCalledTimes(3);
  });

  it("does nothing when disabled or when the interval is not positive", () => {
    const onPoll = vi.fn();
    renderHook(() => useStepPolling({ enabled: false, intervalMs: 1_000, onPoll }));
    renderHook(() => useStepPolling({ enabled: true, intervalMs: 0, onPoll }));
    renderHook(() => useStepPolling({ enabled: true, intervalMs: Number.NaN, onPoll }));
    vi.advanceTimersByTime(10_000);
    expect(onPoll).not.toHaveBeenCalled();
  });

  it("skips ticks while paused and resumes without restarting the timer", () => {
    const onPoll = vi.fn();
    let paused = true;
    const { rerender } = renderHook(() =>
      useStepPolling({ enabled: true, intervalMs: 1_000, paused, onPoll }),
    );
    vi.advanceTimersByTime(2_500);
    expect(onPoll).not.toHaveBeenCalled();
    paused = false;
    rerender();
    vi.advanceTimersByTime(500);
    expect(onPoll).toHaveBeenCalledTimes(1);
  });

  it("always calls the latest onPoll without restarting the timer", () => {
    const first = vi.fn();
    const second = vi.fn();
    let onPoll = first;
    const { rerender } = renderHook(() =>
      useStepPolling({ enabled: true, intervalMs: 1_000, onPoll }),
    );
    vi.advanceTimersByTime(900);
    onPoll = second;
    rerender();
    vi.advanceTimersByTime(100);
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
  });

  it("clears the timer on unmount and when disabled later", () => {
    const onPoll = vi.fn();
    let enabled = true;
    const { rerender, unmount } = renderHook(() =>
      useStepPolling({ enabled, intervalMs: 1_000, onPoll }),
    );
    vi.advanceTimersByTime(1_000);
    expect(onPoll).toHaveBeenCalledTimes(1);
    enabled = false;
    rerender();
    vi.advanceTimersByTime(5_000);
    expect(onPoll).toHaveBeenCalledTimes(1);
    enabled = true;
    rerender();
    unmount();
    vi.advanceTimersByTime(5_000);
    expect(onPoll).toHaveBeenCalledTimes(1);
  });
});
