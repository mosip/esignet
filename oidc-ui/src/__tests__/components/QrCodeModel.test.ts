import { describe, it, expect, beforeEach } from "vitest";
import {
  DEFAULT_ACTIVE_POLL_INTERVAL_SEC,
  DEFAULT_PENDING_POLL_INTERVAL_SEC,
  OpenId4VpStatus,
  QR_DATA_KEYS,
  formatCountdown,
  parseExpiresAt,
  parseOpenId4VpStatus,
  resetRelativeExpiryAnchor,
  resolveExpiresAt,
  resolveQrCodeViewData,
  resolveQrScreen,
  claimAutoInitiate,
  hasAutoInitiated,
  clearAutoInitiate,
  resetAutoInitiate,
  AUTO_INITIATE_RETRY_MS,
  type QrCodeViewData,
  type QrCodeFlowComponent,
} from "../../components/QrCodeComponent/QrCodeModel";

const component = (
  overrides: Partial<QrCodeFlowComponent> = {},
): QrCodeFlowComponent =>
  ({ id: "qr", type: "QR_CODE", ...overrides }) as QrCodeFlowComponent;

describe("parseOpenId4VpStatus", () => {
  it("normalises case and whitespace", () => {
    expect(parseOpenId4VpStatus(" verified ")).toBe(OpenId4VpStatus.VERIFIED);
  });

  it("defaults to PENDING for unknown or non-string values", () => {
    expect(parseOpenId4VpStatus("nope")).toBe(OpenId4VpStatus.PENDING);
    expect(parseOpenId4VpStatus(undefined)).toBe(OpenId4VpStatus.PENDING);
    expect(parseOpenId4VpStatus(42)).toBe(OpenId4VpStatus.PENDING);
  });
});

describe("parseExpiresAt", () => {
  it("parses ISO-8601 strings", () => {
    expect(parseExpiresAt("2026-11-17T10:00:00.000Z")).toBe(
      Date.parse("2026-11-17T10:00:00.000Z"),
    );
  });

  it("treats small numbers as epoch seconds and large ones as milliseconds", () => {
    expect(parseExpiresAt(1_700_000_000)).toBe(1_700_000_000_000);
    expect(parseExpiresAt("1700000000")).toBe(1_700_000_000_000);
    expect(parseExpiresAt(1_700_000_000_000)).toBe(1_700_000_000_000);
  });

  it("returns null for empty or unparsable input", () => {
    expect(parseExpiresAt(undefined)).toBeNull();
    expect(parseExpiresAt("")).toBeNull();
    expect(parseExpiresAt("not a date")).toBeNull();
  });
});

describe("resolveExpiresAt", () => {
  beforeEach(() => resetRelativeExpiryAnchor());

  it("prefers the absolute expiry over the relative one", () => {
    expect(
      resolveExpiresAt(
        "uri-a",
        {
          [QR_DATA_KEYS.expiresAt]: 2_000_000_000_000,
          [QR_DATA_KEYS.expiresIn]: 10,
        },
        1_000,
      ),
    ).toBe(2_000_000_000_000);
  });

  it("anchors a relative expiry to the first time it is seen for a URI", () => {
    expect(
      resolveExpiresAt("uri-a", { [QR_DATA_KEYS.expiresIn]: 60 }, 1_000),
    ).toBe(61_000);
    expect(
      resolveExpiresAt("uri-a", { [QR_DATA_KEYS.expiresIn]: 60 }, 31_000),
    ).toBe(61_000);
    // A new request (new URI) starts over.
    expect(
      resolveExpiresAt("uri-b", { [QR_DATA_KEYS.expiresIn]: 60 }, 31_000),
    ).toBe(91_000);
  });

  it("returns null when neither value is usable", () => {
    expect(resolveExpiresAt("uri-a", {}, 1_000)).toBeNull();
    expect(
      resolveExpiresAt("uri-a", { [QR_DATA_KEYS.expiresIn]: "abc" }, 1_000),
    ).toBeNull();
    expect(
      resolveExpiresAt("uri-a", { [QR_DATA_KEYS.expiresIn]: -5 }, 1_000),
    ).toBeNull();
  });
});

describe("resolveQrCodeViewData", () => {
  beforeEach(() => resetRelativeExpiryAnchor());

  it("applies defaults when additionalData is minimal", () => {
    const view = resolveQrCodeViewData(component(), {
      [QR_DATA_KEYS.walletUri]: "openid4vp://x",
    });
    expect(view).toMatchObject({
      uri: "openid4vp://x",
      status: OpenId4VpStatus.PENDING,
      expiresAtMs: null,
      pollIntervalMs: DEFAULT_PENDING_POLL_INTERVAL_SEC * 1000,
      pollActionRef: "qr",
    });
    expect(view.walletName).toBeUndefined();
  });

  it("switches to the active interval once the status leaves PENDING", () => {
    const view = resolveQrCodeViewData(component(), {
      [QR_DATA_KEYS.walletUri]: "openid4vp://x",
      [QR_DATA_KEYS.status]: "STARTED",
    });
    expect(view.pollIntervalMs).toBe(DEFAULT_ACTIVE_POLL_INTERVAL_SEC * 1000);
  });

  it("lets additionalData win over component-level wallet details", () => {
    const view = resolveQrCodeViewData(
      component({
        walletName: "Component Wallet",
        walletLogoUrl: "/component.png",
        action: { ref: "poll" },
      }),
      {
        [QR_DATA_KEYS.walletUri]: "openid4vp://x",
        [QR_DATA_KEYS.walletName]: "Server Wallet",
        [QR_DATA_KEYS.failureReason]: "why",
        [QR_DATA_KEYS.pollInterval]: "7",
      },
    );
    expect(view).toMatchObject({
      walletName: "Server Wallet",
      walletLogoUrl: "/component.png",
      failureReason: "why",
      pollIntervalMs: 7_000,
      pollActionRef: "poll",
    });
  });

  it("ignores blank strings and non-positive intervals", () => {
    const view = resolveQrCodeViewData(
      component({ source: "  ", pollInterval: 0, walletName: " " }),
      {
        [QR_DATA_KEYS.walletUri]: "openid4vp://x",
        [QR_DATA_KEYS.pollInterval]: -1,
      },
    );
    expect(view.uri).toBe("openid4vp://x");
    expect(view.pollIntervalMs).toBe(DEFAULT_PENDING_POLL_INTERVAL_SEC * 1000);
    expect(view.walletName).toBeUndefined();
  });

  it("does not compute an expiry when the URI is missing", () => {
    const view = resolveQrCodeViewData(component(), {
      [QR_DATA_KEYS.expiresIn]: 30,
    });
    expect(view.uri).toBe("");
    expect(view.expiresAtMs).toBeNull();
  });
});

describe("formatCountdown", () => {
  it("formats m:ss and clamps negatives", () => {
    expect(formatCountdown(125)).toBe("02:05");
    expect(formatCountdown(59.9)).toBe("00:59");
    expect(formatCountdown(0)).toBe("00:00");
    expect(formatCountdown(-3)).toBe("00:00");
  });
});

describe("resolveQrScreen", () => {
  const view = (overrides: Partial<QrCodeViewData> = {}): QrCodeViewData => ({
    uri: "openid4vp://x",
    status: OpenId4VpStatus.PENDING,
    expiresAtMs: null,
    pollIntervalMs: 10_000,
    pollActionRef: "qr",
    hasResponse: true,
    ...overrides,
  });
  const base = { online: true, isLoading: false, locallyExpired: false, autoInitiated: false };

  it("picks the screen for each status", () => {
    expect(resolveQrScreen({ ...base, view: view() })).toBe("waiting");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.STARTED }) })).toBe("scanned");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.RECEIVED }) })).toBe("received");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.VERIFIED }) })).toBe("verifying");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.COMPLETED }) })).toBe("verifying");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.EXPIRED }) })).toBe("expired");
    expect(resolveQrScreen({ ...base, view: view(), locallyExpired: true })).toBe("expired");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.FAILED }) })).toBe("failed");
    expect(resolveQrScreen({ ...base, view: view({ status: OpenId4VpStatus.FAILED, uri: "" }) })).toBe("error");
  });

  it("goes offline for the live screens but keeps failed and expired", () => {
    expect(resolveQrScreen({ ...base, online: false, view: view({ status: OpenId4VpStatus.VERIFIED }) })).toBe("offline");
    expect(resolveQrScreen({ ...base, online: false, view: view() })).toBe("offline");
    expect(resolveQrScreen({ ...base, online: false, view: view({ status: OpenId4VpStatus.FAILED }) })).toBe("failed");
    expect(resolveQrScreen({ ...base, online: false, view: view({ status: OpenId4VpStatus.EXPIRED }) })).toBe("expired");
    expect(resolveQrScreen({ ...base, online: false, view: view({ uri: "", hasResponse: false }) })).toBe("loading");
  });

  it("distinguishes loading from error when the URI is missing", () => {
    const missing = view({ uri: "", hasResponse: false });
    expect(resolveQrScreen({ ...base, view: missing })).toBe("loading");
    expect(resolveQrScreen({ ...base, view: missing, isLoading: true })).toBe("loading");
    expect(resolveQrScreen({ ...base, view: missing, autoInitiated: true })).toBe("error");
    expect(resolveQrScreen({ ...base, view: view({ uri: "", hasResponse: true }) })).toBe("error");
    expect(resolveQrScreen({ ...base, view: view({ uri: "", hasResponse: true }), isLoading: true })).toBe("loading");
  });

  it("detects a response from any openid4vp key or the source key", () => {
    expect(resolveQrCodeViewData(component(), {}).hasResponse).toBe(false);
    expect(resolveQrCodeViewData(component(), { [QR_DATA_KEYS.status]: "PENDING" }).hasResponse).toBe(true);
    expect(resolveQrCodeViewData(component({ source: "custom" }), { custom: "x" }).hasResponse).toBe(true);
    expect(resolveQrCodeViewData(component(), { unrelated: "x" }).hasResponse).toBe(false);
  });
});

describe("auto-initiate guard", () => {
  beforeEach(() => resetAutoInitiate());

  it("claims once per retry window and can be cleared", () => {
    expect(hasAutoInitiated("k", 1_000)).toBe(false);
    expect(claimAutoInitiate("k", 1_000)).toBe(true);
    expect(claimAutoInitiate("k", 1_000 + AUTO_INITIATE_RETRY_MS - 1)).toBe(false);
    expect(hasAutoInitiated("k", 1_000 + AUTO_INITIATE_RETRY_MS - 1)).toBe(true);
    expect(claimAutoInitiate("k", 1_000 + AUTO_INITIATE_RETRY_MS)).toBe(true);
    clearAutoInitiate("k");
    expect(hasAutoInitiated("k", 2_000 + AUTO_INITIATE_RETRY_MS)).toBe(false);
    expect(claimAutoInitiate("other", 1_000)).toBe(true);
  });
});
