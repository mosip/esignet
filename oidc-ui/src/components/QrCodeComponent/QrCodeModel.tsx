import type { EmbeddedFlowComponent } from "@thunderid/react";
import { parseExpiresAt, formatCountdown } from "../../utils/expiry";

export { parseExpiresAt, formatCountdown };

/**
 * Lifecycle of an OpenID4VP presentation request, as reported by the flow
 * executor on every poll (see mosip/esignet#2563, "Business rules").
 *
 * PENDING  → request created, QR shown, nothing scanned yet
 * STARTED  → wallet fetched the request object (QR was scanned)
 * RECEIVED → wallet posted the vp_token, verification in progress
 * VERIFIED → vp_token verified, waiting for the user code on this device
 * COMPLETED/FAILED/EXPIRED → terminal
 */
export const OpenId4VpStatus = {
  PENDING: "PENDING",
  STARTED: "STARTED",
  RECEIVED: "RECEIVED",
  VERIFIED: "VERIFIED",
  COMPLETED: "COMPLETED",
  FAILED: "FAILED",
  EXPIRED: "EXPIRED",
} as const;

export type OpenId4VpStatus =
  (typeof OpenId4VpStatus)[keyof typeof OpenId4VpStatus];

/** Statuses the UI keeps polling in: anything that can still move forward. */
export const POLLING_STATUSES: ReadonlySet<OpenId4VpStatus> = new Set([
  OpenId4VpStatus.PENDING,
  OpenId4VpStatus.STARTED,
  OpenId4VpStatus.RECEIVED,
  OpenId4VpStatus.VERIFIED,
]);

/** Statuses rendered with the QR faded out: it must not be scanned again. */
export const FADED_STATUSES: ReadonlySet<OpenId4VpStatus> = new Set([
  OpenId4VpStatus.STARTED,
  OpenId4VpStatus.RECEIVED,
  OpenId4VpStatus.VERIFIED,
  OpenId4VpStatus.COMPLETED,
  OpenId4VpStatus.FAILED,
  OpenId4VpStatus.EXPIRED,
]);

/**
 * `additionalData` keys the executor publishes with the wait view. The first
 * three are the keys the ThunderID OpenID4VPVerifyExecutor already emits
 * (flow/common/constants.go); the rest are read when present.
 */
export const QR_DATA_KEYS = {
  /** openid4vp:// authorization URI rendered as the QR / deep link. */
  walletUri: "openid4vpWalletUri",
  clientId: "openid4vpClientId",
  requestUri: "openid4vpRequestUri",
  /** One of {@link OpenId4VpStatus}; absent means PENDING. */
  status: "openid4vpRequestStatus",
  /** Absolute expiry of the request: ISO-8601 string or epoch (seconds or ms). */
  expiresAt: "openid4vpRequestUriExpiresAt",
  /** Seconds left on the request, if the executor prefers a relative value. */
  expiresIn: "openid4vpExpiresIn",
  /** Seconds between polls; overrides the component defaults when set. */
  pollInterval: "openid4vpPollIntervalSeconds",
  /** Human readable reason shown on the error screen for FAILED. */
  failureReason: "openid4vpFailureReason",
  walletName: "openid4vpWalletName",
  /** Logo drawn in the middle of the QR code. */
  walletLogoUrl: "openid4vpWalletLogoUrl",
  /** Store / download link shown under the QR ("Don't have …? Download now"). */
  appDownloadUri: "openid4vpAppDownloadUri",
  /** Binding data */
  bindingKey: "openid4vpBinding",
} as const;

/** Prefix shared by every key the OpenID4VP executor publishes. */
const QR_DATA_PREFIX = "openid4vp";

/** Seconds between polls while nothing has been scanned yet. */
export const DEFAULT_PENDING_POLL_INTERVAL_SEC = 10;
/** Seconds between polls once the wallet has picked the request up. */
export const DEFAULT_ACTIVE_POLL_INTERVAL_SEC = 3;
/** Rendered size of the QR code in CSS pixels. */
export const DEFAULT_QR_SIZE = 200;

/**
 * A `QR_CODE` flow component as the esignet flow definition declares it.
 *
 * Polling goes through the step's own action: each poll submits
 * `action.ref` (falling back to the component id) with no inputs, which the
 * flow graph routes back to the OpenID4VP executor, exactly like a "Refresh
 * status" button would. The executor answers with the same view and a
 * refreshed `openid4vpStatus`, so the screen re-renders in place.
 *
 * The same action is submitted once, automatically, when the component mounts
 * without a wallet URI: that is how the request is created when the flow
 * enters the QR prompt before the executor has run. It is also what the
 * "Try again" button of the error screen submits.
 */
export interface QrCodeFlowComponent extends EmbeddedFlowComponent {
  /** `additionalData` key holding the URI to encode. Default: `openid4vpWalletUri`. */
  source?: string;
  /** QR size in CSS pixels. Default: {@link DEFAULT_QR_SIZE}. */
  size?: number;
  /** Display name of the wallet; `additionalData.openid4vpWalletName` wins when present. */
  walletName?: string;
  /** Logo drawn in the middle of the QR; `additionalData.openid4vpWalletLogoUrl` wins. */
  walletLogoUrl?: string;
  /** Store / download link for the wallet; `additionalData.openid4vpAppDownloadUri` wins. */
  appDownloadUri?: string;
  /** Seconds between polls while PENDING. Default: {@link DEFAULT_PENDING_POLL_INTERVAL_SEC}. */
  pollInterval?: number;
  /** Seconds between polls once STARTED/RECEIVED/VERIFIED. Default: {@link DEFAULT_ACTIVE_POLL_INTERVAL_SEC}. */
  activePollInterval?: number;
}

/** Everything the component needs, resolved from the component and `additionalData`. */
export interface QrCodeViewData {
  uri: string;
  status: OpenId4VpStatus;
  /** Epoch milliseconds when the request expires, or null when unknown. */
  expiresAtMs: number | null;
  pollIntervalMs: number;
  walletName?: string;
  walletLogoUrl?: string;
  appDownloadUri?: string;
  failureReason?: string;
  pollActionRef: string;
  /** True when the executor has answered at least once (any `openid4vp*` key is present). */
  hasResponse: boolean;
  bindingKey?: string;
  state?: string;
}

/**
 * Which of the designed screens (eSignet UXD, Desktop 05–12) the component shows.
 *
 * loading   → Desktop 05: the request is being created (no URI yet, first submit in flight)
 * error     → Desktop 06: the executor answered without a URI (or FAILED before one existed)
 * waiting   → Desktop 07: crisp QR, countdown, download link
 * scanned   → Desktop 08: faded QR, "approve on your wallet"
 * received  → Desktop 09: faded QR, "you approved the request", "verifying your credentials"
 * verifying → credential verified: no QR, spinner and status text
 * failed    → Desktop 10: FAILED after a request existed: faded QR, red
 *             "credential verification failed" line and a Retry button
 * expired   → Desktop 11: faded QR, the expiry message and a Retry button; the
 *             local countdown only expires a PENDING request, a scanned one
 *             stays with the wallet
 * offline   → Desktop 12: offline banner above the QR (no action)
 */
export type QrScreen =
  | "loading"
  | "error"
  | "waiting"
  | "scanned"
  | "received"
  | "verifying"
  | "failed"
  | "expired"
  | "offline";

const KNOWN_STATUSES = new Set<string>(Object.values(OpenId4VpStatus));

/** Normalises the executor's status; unknown or missing values count as PENDING. */
export function parseOpenId4VpStatus(raw: unknown): OpenId4VpStatus {
  if (typeof raw !== "string") return OpenId4VpStatus.PENDING;
  const upper = raw.trim().toUpperCase();
  return KNOWN_STATUSES.has(upper)
    ? (upper as OpenId4VpStatus)
    : OpenId4VpStatus.PENDING;
}

const asString = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim() !== "" ? value : undefined;

const asPositiveNumber = (value: unknown): number | undefined => {
  const n = typeof value === "number" ? value : Number(value);
  return Number.isFinite(n) && n > 0 ? n : undefined;
};

/**
 * A relative `expiresIn` is anchored to the moment it is first seen for a given
 * URI, so the countdown does not restart on every poll response (the SDK
 * remounts the renderer around each submit). A new URI starts a new countdown.
 */
let relativeExpiryAnchor: { uri: string; expiresAtMs: number } | null = null;

export function resolveExpiresAt(
  uri: string,
  additionalData: Record<string, unknown>,
  now: number = Date.now(),
): number | null {
  const absolute = parseExpiresAt(additionalData[QR_DATA_KEYS.expiresAt]);
  if (absolute !== null) return absolute;

  const expiresIn = asPositiveNumber(additionalData[QR_DATA_KEYS.expiresIn]);
  if (expiresIn === undefined) return null;

  if (relativeExpiryAnchor?.uri !== uri) {
    relativeExpiryAnchor = { uri, expiresAtMs: now + expiresIn * 1000 };
  }
  return relativeExpiryAnchor.expiresAtMs;
}

/** Test hook: forget the anchored relative expiry. */
export function resetRelativeExpiryAnchor(): void {
  relativeExpiryAnchor = null;
}

/**
 * Guards the automatic first submit. The SDK unmounts the renderer around every
 * submit, so the memory has to outlive the component: a step is auto-initiated
 * at most once per {@link AUTO_INITIATE_RETRY_MS}, which stops a backend that
 * never returns a URI from being hammered while still letting the user come
 * back to the step later.
 */
export const AUTO_INITIATE_RETRY_MS = 15_000;
const autoInitiateAttempts = new Map<string, number>();

/** True when an automatic submit for `key` happened recently. */
export function hasAutoInitiated(key: string, now: number = Date.now()): boolean {
  const last = autoInitiateAttempts.get(key);
  return last !== undefined && now - last < AUTO_INITIATE_RETRY_MS;
}

/** Records an automatic submit for `key`; false when one happened recently. */
export function claimAutoInitiate(key: string, now: number = Date.now()): boolean {
  if (hasAutoInitiated(key, now)) return false;
  autoInitiateAttempts.set(key, now);
  return true;
}

/** Forgets the automatic submit for `key` (a URI arrived, or the user retries). */
export function clearAutoInitiate(key: string): void {
  autoInitiateAttempts.delete(key);
}

/** Test hook: forget every automatic submit. */
export function resetAutoInitiate(): void {
  autoInitiateAttempts.clear();
}

/** Storing binding data */

export function resolveQrCodeViewData(
  component: QrCodeFlowComponent,
  additionalData: Record<string, unknown> = {},
): QrCodeViewData {
  const sourceKey = asString(component.source) ?? QR_DATA_KEYS.walletUri;
  const uri = asString(additionalData[sourceKey]) ?? "";
  const status = parseOpenId4VpStatus(additionalData[QR_DATA_KEYS.status]);

  const pendingSec =
    asPositiveNumber(component.pollInterval) ??
    DEFAULT_PENDING_POLL_INTERVAL_SEC;
  const activeSec =
    asPositiveNumber(component.activePollInterval) ??
    DEFAULT_ACTIVE_POLL_INTERVAL_SEC;
  const overrideSec = asPositiveNumber(
    additionalData[QR_DATA_KEYS.pollInterval],
  );
  const pollIntervalSec =
    overrideSec ?? (status === OpenId4VpStatus.PENDING ? pendingSec : activeSec);

  const hasResponse = Object.keys(additionalData).some(
    (key) =>
      key === sourceKey ||
      (key.startsWith(QR_DATA_PREFIX) && additionalData[key] !== undefined),
  );

  const url = new URLSearchParams(window.location.search);

  return {
    uri,
    status,
    expiresAtMs: uri ? resolveExpiresAt(uri, additionalData) : null,
    pollIntervalMs: pollIntervalSec * 1000,
    walletName:
      asString(additionalData[QR_DATA_KEYS.walletName]) ??
      asString(component.walletName),
    walletLogoUrl:
      asString(additionalData[QR_DATA_KEYS.walletLogoUrl]) ??
      asString(component.walletLogoUrl),
    appDownloadUri:
      asString(additionalData[QR_DATA_KEYS.appDownloadUri]) ??
      asString(component.appDownloadUri),
    failureReason: asString(additionalData[QR_DATA_KEYS.failureReason]),
    pollActionRef: asString(component.action?.ref) ?? component.id,
    hasResponse,
    bindingKey: asString(additionalData[QR_DATA_KEYS.bindingKey]) ?? "",
    state: url.get("state") ?? "",
  };
}

/** Picks the screen to show for the resolved view and the environment. */
export function resolveQrScreen(input: {
  view: QrCodeViewData;
  online: boolean;
  isLoading: boolean;
  locallyExpired: boolean;
  autoInitiated: boolean;
}): QrScreen {
  const { view, online, isLoading, locallyExpired, autoInitiated } = input;
  if (view.status === OpenId4VpStatus.FAILED) {
    return view.uri ? "failed" : "error";
  }
  if (!view.uri) {
    if (isLoading) return "loading";
    return view.hasResponse || autoInitiated ? "error" : "loading";
  }
  if (view.status === OpenId4VpStatus.EXPIRED || locallyExpired) return "expired";
  // The offline banner sits above the QR, so it only replaces the live screens.
  if (!online) return "offline";
  if (view.status === OpenId4VpStatus.PENDING) return "waiting";
  if (view.status === OpenId4VpStatus.STARTED) return "scanned";
  if (view.status === OpenId4VpStatus.RECEIVED) return "received";
  return "verifying";
}
