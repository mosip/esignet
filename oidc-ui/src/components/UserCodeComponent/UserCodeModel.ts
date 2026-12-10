import type { EmbeddedFlowComponent } from "@thunderid/react";
import { parseExpiresAt } from "../../utils/expiry";
import {
  normalizeUserCodeLength,
  normalizeUserCodeMode,
  type UserCodeLength,
  type UserCodeMode,
} from "./userCode";

/** `additionalData` keys the user-code step reads when present. */
export const USER_CODE_DATA_KEYS = {
  /** Absolute expiry of the code: ISO-8601 string or epoch (seconds or ms). */
  expiresAt: "openid4vpUserCodeExpiresAt",
  /** Seconds left on the code, if the executor prefers a relative value. */
  expiresIn: "openid4vpUserCodeExpiresIn",
  /** Set (any non-empty value, e.g. "INVALID") when the previous code did not match. */
  error: "openid4vpUserCodeError",
  /** Attempts left, shown as a pill under the countdown. */
  attemptsLeft: "openid4vpUserCodeAttemptsLeft",
  /** Full lifetime of the code in seconds; words the expired screen ("one minute"). */
  validitySecs: "openid4vpUserCodeValiditySecs",
} as const;

/** Flow action submitted by "Start again" on the expired screen when none is configured. */
export const DEFAULT_RESTART_ACTION = "BACK_BUTTON";

/**
 * A `USER_CODE` flow component as the esignet flow definition declares it.
 * Every option is optional; the defaults are 6 alphanumeric boxes with a
 * divider, editable, empty, with the expiry countdown shown.
 */
export interface UserCodeFlowComponent extends EmbeddedFlowComponent {
  /** Number of boxes: 4, 6 or 8. Default 6. */
  length?: number | string;
  /** Draw a divider in the middle. Default true. */
  showDivider?: boolean | string;
  /** "numeric" or "alphanumeric". Default alphanumeric. */
  inputMode?: string;
  /** Not editable (same look). Default false. */
  disabled?: boolean | string;
  /** Prefilled value. Default none. */
  value?: string;
  /** Show the expiry countdown. Default true. */
  showExpiry?: boolean | string;
  /** `additionalData` key with the absolute expiry. Default `openid4vpUserCodeExpiresAt`. */
  expiresAtSource?: string;
  /** `additionalData` key with the relative expiry. Default `openid4vpUserCodeExpiresIn`. */
  expiresInSource?: string;
  /** `additionalData` key with the code's lifetime in seconds. Default `openid4vpUserCodeValiditySecs`. */
  validitySource?: string;
  /** Flow action "Start again" submits once the code expired. Default `BACK_BUTTON`. */
  restartAction?: string;
}

export interface UserCodeConfig {
  length: UserCodeLength;
  showDivider: boolean;
  mode: UserCodeMode;
  disabled: boolean;
  prefill: string;
  showExpiry: boolean;
  /** Epoch milliseconds, or null when the step has no expiry. */
  expiresAtMs: number | null;
  /** True when the server reported that the previous code did not match. */
  serverError: boolean;
  /** Attempts left reported by the server, or null. */
  attemptsLeft: number | null;
  /** Lifetime of a code in whole seconds, or null when the server did not say. */
  validitySecs: number | null;
  restartAction: string;
}

/** Reads a yaml boolean that may arrive as a real boolean or as "true"/"false". */
export function parseFlag(raw: unknown, fallback: boolean): boolean {
  if (typeof raw === "boolean") return raw;
  if (typeof raw === "string") {
    const v = raw.trim().toLowerCase();
    if (v === "true") return true;
    if (v === "false") return false;
  }
  return fallback;
}

const asString = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim() !== "" ? value.trim() : undefined;

const asPositiveNumber = (value: unknown): number | undefined => {
  const n = typeof value === "number" ? value : Number(value);
  return Number.isFinite(n) && n > 0 ? n : undefined;
};

const asCount = (value: unknown): number | null => {
  const n = typeof value === "number" ? value : Number(value);
  return value !== undefined && value !== null && value !== "" && Number.isFinite(n)
    ? Math.max(0, Math.floor(n))
    : null;
};

/**
 * A relative expiry is anchored the first time it is seen for a component, so
 * the countdown does not restart when the SDK re-renders the step (for example
 * after a wrong code).
 */
const relativeExpiryAnchors = new Map<string, number>();

/** Test hook: forget every anchored relative expiry. */
export function resetUserCodeExpiryAnchors(): void {
  relativeExpiryAnchors.clear();
}

export function resolveUserCodeConfig(
  component: UserCodeFlowComponent,
  additionalData: Record<string, unknown> = {},
  now: number = Date.now(),
): UserCodeConfig {
  const expiresAtKey =
    asString(component.expiresAtSource) ?? USER_CODE_DATA_KEYS.expiresAt;
  const expiresInKey =
    asString(component.expiresInSource) ?? USER_CODE_DATA_KEYS.expiresIn;
  const validityKey =
    asString(component.validitySource) ?? USER_CODE_DATA_KEYS.validitySecs;
  const validity = asPositiveNumber(additionalData[validityKey]);

  let expiresAtMs = parseExpiresAt(additionalData[expiresAtKey]);
  if (expiresAtMs === null) {
    const expiresIn = asPositiveNumber(additionalData[expiresInKey]);
    if (expiresIn !== undefined) {
      const anchorKey = `${component.id}:${expiresIn}`;
      const anchored = relativeExpiryAnchors.get(anchorKey);
      expiresAtMs = anchored ?? now + expiresIn * 1000;
      if (anchored === undefined) relativeExpiryAnchors.set(anchorKey, expiresAtMs);
    }
  }

  return {
    length: normalizeUserCodeLength(component.length),
    showDivider: parseFlag(component.showDivider, true),
    mode: normalizeUserCodeMode(component.inputMode),
    disabled: parseFlag(component.disabled, false),
    prefill: asString(component.value) ?? "",
    showExpiry: parseFlag(component.showExpiry, true),
    expiresAtMs,
    serverError: asString(additionalData[USER_CODE_DATA_KEYS.error]) !== undefined,
    attemptsLeft: asCount(additionalData[USER_CODE_DATA_KEYS.attemptsLeft]),
    validitySecs: validity === undefined ? null : Math.round(validity),
    restartAction: asString(component.restartAction) ?? DEFAULT_RESTART_ACTION,
  };
}
