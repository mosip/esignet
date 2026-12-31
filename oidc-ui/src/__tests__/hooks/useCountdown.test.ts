import { describe, it, expect, vi, afterEach } from "vitest";
import { renderHook, act } from "@testing-library/react";

import useCountdown from "../../hooks/useCountdown";
import useOnlineStatus from "../../hooks/useOnlineStatus";
import { formatCountdown, parseExpiresAt, secondsUntil } from "../../utils/expiry";

afterEach(() => {
  vi.useRealTimers();
});

describe("expiry utils", () => {
  it("parses ISO strings and epoch seconds/milliseconds", () => {
    expect(parseExpiresAt("2026-11-19T10:00:00.000Z")).toBe(
      Date.parse("2026-11-19T10:00:00.000Z"),
    );
    expect(parseExpiresAt(1_700_000_000)).toBe(1_700_000_000_000);
    expect(parseExpiresAt("1700000000000")).toBe(1_700_000_000_000);
    expect(parseExpiresAt("")).toBeNull();
    expect(parseExpiresAt(null)).toBeNull();
    expect(parseExpiresAt("not a date")).toBeNull();
  });

  it("formats and computes seconds left", () => {
    expect(formatCountdown(125)).toBe("02:05");
    expect(formatCountdown(-3)).toBe("00:00");
    expect(secondsUntil(null)).toBeNull();
    expect(secondsUntil(10_000, 7_500)).toBe(3);
    expect(secondsUntil(1_000, 5_000)).toBe(0);
  });
});

describe("useCountdown", () => {
  it("counts down every second while active and stops at zero", () => {
    vi.useFakeTimers();
    const target = Date.now() + 2_500;
    const { result } = renderHook(() => useCountdown(target));
    expect(result.current).toBe(3);
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toBe(2);
    act(() => vi.advanceTimersByTime(5_000));
    expect(result.current).toBe(0);
  });

  it("returns null without an expiry and freezes when inactive", () => {
    vi.useFakeTimers();
    expect(renderHook(() => useCountdown(null)).result.current).toBeNull();
    const { result } = renderHook(() => useCountdown(Date.now() + 5_000, false));
    expect(result.current).toBe(5);
    act(() => vi.advanceTimersByTime(3_000));
    expect(result.current).toBe(5);
  });

  it("resyncs immediately when re-activated after time has elapsed", () => {
    vi.useFakeTimers();
    const target = Date.now() + 5_000;
    const { result, rerender } = renderHook(
      ({ active }) => useCountdown(target, active),
      { initialProps: { active: false } },
    );
    expect(result.current).toBe(5);
    act(() => vi.advanceTimersByTime(3_000));
    expect(result.current).toBe(5);

    rerender({ active: true });
    act(() => vi.advanceTimersByTime(0));
    expect(result.current).toBe(2);
  });
});

describe("useOnlineStatus", () => {
  it("follows navigator.onLine and the online/offline events", () => {
    let online = true;
    Object.defineProperty(window.navigator, "onLine", {
      configurable: true,
      get: () => online,
    });
    const { result } = renderHook(() => useOnlineStatus());
    expect(result.current).toBe(true);
    act(() => {
      online = false;
      window.dispatchEvent(new Event("offline"));
    });
    expect(result.current).toBe(false);
    act(() => {
      online = true;
      window.dispatchEvent(new Event("online"));
    });
    expect(result.current).toBe(true);
  });
});
