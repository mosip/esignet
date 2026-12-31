import { useEffect, useState } from "react";
import { secondsUntil } from "../utils/expiry";

/**
 * Seconds left until `expiresAtMs`, refreshed every second while `active`.
 * Returns null when there is no expiry. The value never goes below zero, so
 * callers can treat `=== 0` as "expired".
 */
export default function useCountdown(
  expiresAtMs: number | null,
  active: boolean = true,
): number | null {
  const [now, setNow] = useState<number>(() => Date.now());

  useEffect(() => {
    if (!active || expiresAtMs === null) return undefined;
    const syncId = setTimeout(() => setNow(Date.now()), 0);
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      clearTimeout(syncId);
      clearInterval(id);
    };
  }, [active, expiresAtMs]);

  return secondsUntil(expiresAtMs, now);
}
