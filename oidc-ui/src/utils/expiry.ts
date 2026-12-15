/**
 * Parses an absolute expiry. Accepts ISO-8601 strings and epoch values in
 * seconds or milliseconds (anything below 1e12 is treated as seconds).
 */
export function parseExpiresAt(raw: unknown): number | null {
  if (raw === undefined || raw === null || raw === "") return null;
  const numeric = typeof raw === "number" ? raw : Number(raw);
  if (Number.isFinite(numeric)) {
    return numeric < 1e12 ? numeric * 1000 : numeric;
  }
  const parsed = Date.parse(String(raw));
  return Number.isNaN(parsed) ? null : parsed;
}

/** Countdowns are highlighted once fewer seconds than this remain (eSignet UXD). */
export const EXPIRY_WARNING_SEC = 30;

/** Formats whole seconds as mm:ss for countdowns ("01:45", as the UXD frames show). */
export function formatCountdown(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const m = Math.floor(safe / 60);
  const s = safe % 60;
  return `${m.toString().padStart(2, "0")}:${s.toString().padStart(2, "0")}`;
}

/** Seconds left until `expiresAtMs`, never negative; null when there is no expiry. */
export function secondsUntil(
  expiresAtMs: number | null,
  now: number = Date.now(),
): number | null {
  if (expiresAtMs === null) return null;
  return Math.max(0, Math.ceil((expiresAtMs - now) / 1000));
}
