import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, act, cleanup, fireEvent } from "@testing-library/react";
import React from "react";

import QrCodeComponent from "../../components/QrCodeComponent/QrCodeComponent";
import QrCodeRenderer from "../../components/QrCodeComponent/QrCodeRenderer";
import {
  AUTO_INITIATE_RETRY_MS,
  OpenId4VpStatus,
  QR_DATA_KEYS,
  resetAutoInitiate,
  resetRelativeExpiryAnchor,
  type QrCodeFlowComponent,
} from "../../components/QrCodeComponent/QrCodeModel";

import type { ComponentRenderContext } from "@thunderid/react";

// t() echoes the key and appends any params so assertions can check interpolation.
const mockT = vi.fn((key: string, params?: Record<string, string | number>) =>
  params && Object.keys(params).length > 0
    ? `${key}|${Object.entries(params)
        .map(([k, v]) => `${k}=${v}`)
        .join(",")}`
    : key,
);

vi.mock("@thunderid/react", async (importOriginal) => {
  const original = await importOriginal<typeof import("@thunderid/react")>();
  return {
    ...original,
    useTranslation: () => ({ t: mockT }),
  };
});

vi.mock("qrcode.react", () => ({
  QRCodeSVG: (props: {
    value: string;
    size?: number;
    title?: string;
    imageSettings?: { src: string; width: number };
  }) =>
    React.createElement("svg", {
      "data-testid": "qr-svg",
      "data-value": props.value,
      "data-size": props.size,
      "data-logo": props.imageSettings?.src ?? "",
      "data-logo-size": props.imageSettings?.width ?? "",
      "aria-label": props.title,
    }),
}));

const WALLET_URI =
  "openid4vp://authorize?client_id=x509_san_dns%3Aesignet.example&request_uri=https%3A%2F%2Fesignet.example%2Fopenid4vp%2Frequest%3Fstate%3Dabc";

function makeComponent(
  overrides: Partial<QrCodeFlowComponent> = {},
): QrCodeFlowComponent {
  return {
    id: "wallet_qr",
    type: "QR_CODE",
    action: { ref: "poll_wallet_status", eventType: "TRIGGER" },
    ...overrides,
  } as QrCodeFlowComponent;
}

/** A context whose additionalData already holds the wallet URI (the request exists). */
function makeContext(
  additionalData: Record<string, unknown> = {},
  overrides: Partial<ComponentRenderContext> = {},
): ComponentRenderContext {
  return {
    onSubmit: vi.fn(),
    onInputChange: vi.fn(),
    formValues: {},
    formErrors: {},
    touchedFields: {},
    resetForm: vi.fn(),
    isLoading: false,
    additionalData: {
      [QR_DATA_KEYS.walletUri]: WALLET_URI,
      ...additionalData,
    },
    ...overrides,
  } as unknown as ComponentRenderContext;
}

/** A context with no wallet data at all (the flow entered the prompt before the executor ran). */
function makeEmptyContext(
  overrides: Partial<ComponentRenderContext> = {},
): ComponentRenderContext {
  return makeContext({}, { additionalData: {}, ...overrides });
}

const renderQr = (
  component = makeComponent(),
  context = makeContext(),
): ComponentRenderContext => {
  render(<QrCodeComponent component={component} context={context} />);
  return context;
};

const screenOf = () => screen.getByTestId("qr-code-component").dataset.screen;
const statusOf = () => screen.getByTestId("qr-code-component").dataset.status;
const expectPollSubmit = (context: ComponentRenderContext, times: number) => {
  expect(context.onSubmit).toHaveBeenCalledTimes(times);
  if (times > 0) {
    expect(context.onSubmit).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "poll_wallet_status" }),
      {},
      true,
    );
  }
};

let online = true;
beforeEach(() => {
  online = true;
  Object.defineProperty(window.navigator, "onLine", {
    configurable: true,
    get: () => online,
  });
  vi.clearAllMocks();
  resetRelativeExpiryAnchor();
  resetAutoInitiate();
});

const goOffline = () =>
  act(() => {
    online = false;
    window.dispatchEvent(new Event("offline"));
  });
const goOnline = () =>
  act(() => {
    online = true;
    window.dispatchEvent(new Event("online"));
  });

describe("QrCodeComponent — Desktop 05/06: preparing the request", () => {
  it("shows the loading screen and submits the poll action once when no wallet data is present", () => {
    const context = renderQr(makeComponent(), makeEmptyContext());

    expect(screenOf()).toBe("loading");
    expect(screen.getByTestId("qr-code-loading")).toHaveTextContent(
      "wallet.loading_title",
    );
    expect(screen.getByTestId("ring-spinner")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-svg")).toBeNull();
    expectPollSubmit(context, 1);
  });

  it("does not submit again while the first automatic submit is still recent", () => {
    renderQr(makeComponent(), makeEmptyContext());
    cleanup();
    const second = renderQr(makeComponent(), makeEmptyContext());

    // The SDK remounts the renderer around the submit; the second mount must not resubmit.
    expect(second.onSubmit).not.toHaveBeenCalled();
    expect(screenOf()).toBe("error");
  });

  it("submits again once the retry window has passed", () => {
    vi.useFakeTimers();
    try {
      renderQr(makeComponent(), makeEmptyContext());
      cleanup();
      vi.advanceTimersByTime(AUTO_INITIATE_RETRY_MS + 1);
      const second = renderQr(makeComponent(), makeEmptyContext());
      expect(second.onSubmit).toHaveBeenCalledTimes(1);
      expect(screenOf()).toBe("loading");
    } finally {
      vi.useRealTimers();
    }
  });

  it("does not submit while the SDK is already submitting or without onSubmit", () => {
    const context = renderQr(
      makeComponent(),
      makeEmptyContext({ isLoading: true }),
    );
    expect(screenOf()).toBe("loading");
    expect(context.onSubmit).not.toHaveBeenCalled();
    cleanup();
    renderQr(makeComponent(), makeEmptyContext({ onSubmit: undefined }));
    expect(screenOf()).toBe("loading");
  });

  it("shows the error banner with a Try again button when the executor answered without a URI", () => {
    const context = renderQr(
      makeComponent(),
      makeContext(
        {},
        {
          additionalData: {
            [QR_DATA_KEYS.status]: "PENDING",
            openid4vpWalletName: "Inji Wallet",
          },
        },
      ),
    );

    expect(screenOf()).toBe("error");
    const banner = screen.getByRole("alert");
    expect(banner).toHaveTextContent(
      "wallet.error_title|walletName=Inji Wallet",
    );
    expect(banner).toHaveTextContent("wallet.error_desc");
    expect(context.onSubmit).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("qr-code-retry-button"));
    expectPollSubmit(context, 1);
  });

  it("lets Try again create a new request even right after the automatic submit", () => {
    renderQr(makeComponent(), makeEmptyContext());
    cleanup();
    const second = renderQr(makeComponent(), makeEmptyContext());
    expect(screenOf()).toBe("error");

    fireEvent.click(screen.getByTestId("qr-code-retry-button"));
    expectPollSubmit(second, 1);
  });

  it("shows the faded QR, the failed line and Retry on FAILED after a scan, and stops polling", () => {
    vi.useFakeTimers();
    try {
      const context = renderQr(
        makeComponent(),
        makeContext({
          [QR_DATA_KEYS.status]: "FAILED",
          openid4vpWalletName: "Inji",
          openid4vpFailureReason: "Presentation rejected",
        }),
      );
      expect(screenOf()).toBe("failed");
      expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
        "wallet.status.received_subtitle|walletName=Inji",
      );
      expect(screen.getByTestId("qr-code-frame")).toHaveClass(
        "qr-code-frame--faded",
      );
      expect(screen.getByTestId("qr-code-failed")).toHaveTextContent(
        "wallet.status.failed",
      );
      expect(screen.queryByTestId("qr-code-error")).toBeNull();
      expect(screen.queryByTestId("qr-code-status-message")).toBeNull();
      expect(screen.queryByTestId("qr-code-countdown")).toBeNull();
      expect(screen.queryByTestId("qr-code-download")).toBeNull();
      act(() => vi.advanceTimersByTime(30_000));
      expect(context.onSubmit).not.toHaveBeenCalled();

      const retry = screen.getByTestId("qr-code-retry-button");
      expect(retry).toHaveTextContent("wallet.retry");
      fireEvent.click(retry);
      expectPollSubmit(context, 1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows the error banner with the server reason on FAILED before a request existed", () => {
    renderQr(
      makeComponent(),
      makeContext(
        {
          [QR_DATA_KEYS.status]: "FAILED",
          openid4vpFailureReason: "Presentation rejected",
        },
        {
          additionalData: {
            [QR_DATA_KEYS.status]: "FAILED",
            openid4vpFailureReason: "Presentation rejected",
          },
        },
      ),
    );
    expect(screenOf()).toBe("error");
    expect(screen.getByText("Presentation rejected")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-svg")).toBeNull();
    expect(screen.getByTestId("qr-code-retry-button")).toBeInTheDocument();
  });

  it("hides Retry when the step cannot be submitted", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "FAILED" }, { onSubmit: undefined }),
    );
    expect(screenOf()).toBe("failed");
    expect(screen.queryByTestId("qr-code-retry-button")).toBeNull();
  });

  it("keeps the QR when a response arrives after the automatic submit", () => {
    renderQr(makeComponent(), makeEmptyContext());
    cleanup();
    renderQr(makeComponent(), makeContext());
    expect(screenOf()).toBe("waiting");
    expect(screen.getByTestId("qr-svg").getAttribute("data-value")).toBe(
      WALLET_URI,
    );
  });
});

describe("QrCodeComponent — Desktop 07: waiting to scan", () => {
  it("renders the subtitle, the QR, the waiting status and the countdown", () => {
    renderQr(
      makeComponent(),
      makeContext({
        openid4vpWalletName: "Inji Wallet",
        openid4vpExpiresIn: 105,
      }),
    );

    expect(screenOf()).toBe("waiting");
    expect(statusOf()).toBe(OpenId4VpStatus.PENDING);
    expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
      "wallet.scan_title",
    );
    expect(screen.getByTestId("qr-svg").getAttribute("data-value")).toBe(
      WALLET_URI,
    );
    expect(screen.getByTestId("qr-code-frame")).not.toHaveClass(
      "qr-code-frame--faded",
    );
    expect(screen.getByTestId("qr-code-status-message")).toHaveTextContent(
      "wallet.status.pending|walletName=Inji Wallet",
    );
    expect(screen.getByTestId("qr-code-countdown")).toHaveTextContent(
      "wallet.expires_in 01:45",
    );
    expect(
      screen.getByTestId("qr-code-countdown").querySelector("strong"),
    ).toHaveTextContent("01:45");
    expect(screen.getByTestId("qr-code-countdown")).not.toHaveClass(
      "qr-code-countdown--warning",
    );
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByTestId("qr-code-download")).toBeNull();
  });

  it("shows the download link when the wallet has a download URI", () => {
    renderQr(
      makeComponent({ appDownloadUri: "https://store.example/component" }),
      makeContext({
        openid4vpWalletName: "Inji",
        openid4vpAppDownloadUri: "https://store.example/inji",
      }),
    );
    expect(screen.getByTestId("qr-code-download")).toHaveTextContent(
      "wallet.dont_have_wallet|walletName=Inji",
    );
    const link = screen.getByTestId("qr-code-download-link");
    expect(link).toHaveAttribute("href", "https://store.example/inji");
    expect(link).toHaveTextContent("wallet.download_now");
  });

  it("draws the wallet logo from additionalData in the middle of the QR, over the component's", () => {
    renderQr(
      makeComponent({ walletLogoUrl: "/images/component.png", size: 240 }),
      makeContext({ openid4vpWalletLogoUrl: "/images/inji.png" }),
    );
    const svg = screen.getByTestId("qr-svg");
    expect(svg.getAttribute("data-logo")).toBe("/images/inji.png");
    expect(svg.getAttribute("data-logo-size")).toBe("60");
    expect(svg.getAttribute("data-size")).toBe("240");
    // The visible logo is the rounded tile drawn over the excavated centre.
    const tile = screen.getByTestId("qr-code-logo");
    expect(tile.querySelector("img")?.getAttribute("src")).toBe(
      "/images/inji.png",
    );
  });

  it("falls back to the component's logo and to no logo", () => {
    renderQr(makeComponent({ walletLogoUrl: "/images/wallet.png" }));
    expect(screen.getByTestId("qr-svg").getAttribute("data-logo")).toBe(
      "/images/wallet.png",
    );
    cleanup();
    renderQr();
    expect(screen.getByTestId("qr-svg").getAttribute("data-logo")).toBe("");
    expect(screen.queryByTestId("qr-code-logo")).toBeNull();
  });

  it("reads the URI from a custom source key", () => {
    renderQr(
      makeComponent({ source: "customUri" }),
      makeContext({}, { additionalData: { customUri: "openid4vp://custom" } }),
    );
    expect(screen.getByTestId("qr-svg").getAttribute("data-value")).toBe(
      "openid4vp://custom",
    );
  });

  it("prefers the component label and falls back to a generic wallet name", () => {
    renderQr(makeComponent({ label: "custom.heading", walletName: "Wallet A" }));
    expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
      "custom.heading|walletName=Wallet A",
    );
    cleanup();
    renderQr();
    expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
      "wallet.scan_title",
    );
  });

  it("shows a countdown from an absolute expiry and none without one", () => {
    renderQr(
      makeComponent(),
      makeContext({
        [QR_DATA_KEYS.expiresAt]: new Date(Date.now() + 125_000).toISOString(),
      }),
    );
    expect(screen.getByTestId("qr-code-countdown").textContent).toMatch(
      /02:0[45]$/,
    );
    cleanup();
    renderQr();
    expect(screen.queryByTestId("qr-code-countdown")).toBeNull();
  });

  it("accepts a lower-case status and treats an unknown one as pending", () => {
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "started" }));
    expect(statusOf()).toBe(OpenId4VpStatus.STARTED);
    cleanup();
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "WHATEVER" }));
    expect(statusOf()).toBe(OpenId4VpStatus.PENDING);
    expect(screenOf()).toBe("waiting");
  });
});

describe("QrCodeComponent — Desktop 08/09: after the scan", () => {
  it("fades the QR and asks to approve on the phone once the wallet opened the request", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "STARTED", openid4vpExpiresIn: 60 }),
    );

    expect(screenOf()).toBe("scanned");
    expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
      "wallet.status.started_subtitle|walletName=wallet.default_name",
    );
    expect(screen.getByTestId("qr-code-frame")).toHaveClass(
      "qr-code-frame--faded",
    );
    expect(screen.getByTestId("qr-code-frame")).toHaveAttribute(
      "aria-hidden",
      "true",
    );
    expect(screen.getByTestId("qr-code-status-message")).toHaveTextContent(
      "wallet.status.started",
    );
    expect(screen.queryByTestId("qr-code-countdown")).toBeNull();
  });

  it("keeps the faded QR with the approved subtitle and the verifying line once RECEIVED", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "RECEIVED", openid4vpWalletName: "Inji" }),
    );

    expect(screenOf()).toBe("received");
    expect(screen.getByTestId("qr-code-subtitle").textContent).toBe(
      "wallet.status.received_subtitle|walletName=Inji",
    );
    expect(screen.getByTestId("qr-code-frame")).toHaveClass(
      "qr-code-frame--faded",
    );
    expect(screen.getByTestId("qr-code-status-message")).toHaveTextContent(
      "wallet.status.received",
    );
    expect(screen.getByTestId("ring-spinner")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-code-verifying")).toBeNull();
    expect(screen.queryByTestId("qr-code-countdown")).toBeNull();
    expect(screen.queryByTestId("qr-code-download")).toBeNull();
  });

  it("hides the QR and shows the verifying screen once VERIFIED", () => {
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "VERIFIED" }));

    expect(screenOf()).toBe("verifying");
    expect(screen.queryByTestId("qr-svg")).toBeNull();
    expect(screen.queryByTestId("qr-code-subtitle")).toBeNull();
    const state = screen.getByTestId("qr-code-verifying");
    expect(state).toHaveTextContent("wallet.status.verified");
    expect(state).toHaveTextContent("wallet.status.verified_desc");
    expect(screen.getByTestId("ring-spinner")).toBeInTheDocument();
  });

  it("keeps the verifying screen once verified, also for COMPLETED", () => {
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "VERIFIED" }));
    expect(screenOf()).toBe("verifying");
    expect(screen.getByTestId("qr-code-verifying")).toHaveTextContent(
      "wallet.status.verified",
    );
    cleanup();
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "COMPLETED" }));
    expect(screenOf()).toBe("verifying");
  });
});

describe("QrCodeComponent — Desktop 11/12: expired and offline", () => {
  it("shows the expiry line, a Retry button and the download link on a server-side EXPIRED", () => {
    const context = renderQr(
      makeComponent(),
      makeContext({
        [QR_DATA_KEYS.status]: "EXPIRED",
        openid4vpAppDownloadUri: "https://store.example/inji",
      }),
    );

    expect(screenOf()).toBe("expired");
    expect(screen.getByTestId("qr-code-frame")).toHaveClass(
      "qr-code-frame--faded",
    );
    expect(screen.getByTestId("qr-code-expired")).toHaveTextContent(
      "wallet.expired_title",
    );
    expect(screen.getByTestId("qr-code-download-link")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-code-countdown")).toBeNull();

    const retry = screen.getByTestId("qr-code-retry-button");
    expect(retry).toHaveTextContent("wallet.retry");
    fireEvent.click(retry);
    expectPollSubmit(context, 1);
  });

  it("hides Retry on the expired screen when the step cannot be submitted", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "EXPIRED" }, { onSubmit: undefined }),
    );
    expect(screenOf()).toBe("expired");
    expect(screen.queryByTestId("qr-code-retry-button")).toBeNull();
  });

  it("shows the offline banner above the QR, keeps the QR and countdown, and resumes when back online", () => {
    vi.useFakeTimers();
    try {
      online = false;
      const context = renderQr(
        makeComponent(),
        makeContext({ openid4vpExpiresIn: 72 }),
      );

      expect(screenOf()).toBe("offline");
      const banner = screen.getByTestId("qr-code-offline");
      expect(banner).toHaveAttribute("role", "alert");
      expect(banner).toHaveTextContent("wallet.offline_title");
      expect(banner).toHaveTextContent("wallet.offline_desc");
      expect(screen.getByTestId("qr-svg")).toBeInTheDocument();
      expect(screen.getByTestId("qr-code-frame")).not.toHaveClass(
        "qr-code-frame--faded",
      );
      expect(screen.getByTestId("qr-code-countdown")).toHaveTextContent("01:12");
      expect(screen.queryByRole("button")).toBeNull();
      act(() => vi.advanceTimersByTime(30_000));
      expect(context.onSubmit).not.toHaveBeenCalled();

      goOnline();
      expect(screenOf()).toBe("waiting");
      act(() => vi.advanceTimersByTime(10_000));
      expectPollSubmit(context, 1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("switches to the offline screen when the connection drops and does not create a request offline", () => {
    renderQr();
    expect(screenOf()).toBe("waiting");
    goOffline();
    expect(screenOf()).toBe("offline");
    cleanup();

    online = false;
    const context = renderQr(makeComponent(), makeEmptyContext());
    expect(screenOf()).toBe("loading");
    expect(context.onSubmit).not.toHaveBeenCalled();
  });

  it("keeps the failed and expired screens while offline", () => {
    online = false;
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "FAILED" }));
    expect(screenOf()).toBe("failed");
    cleanup();
    online = false;
    renderQr(makeComponent(), makeContext({ [QR_DATA_KEYS.status]: "EXPIRED" }));
    expect(screenOf()).toBe("expired");
  });
});

describe("QrCodeComponent — polling and countdown (fake timers)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("polls slowly while PENDING (default 10s)", () => {
    const context = renderQr();
    act(() => vi.advanceTimersByTime(9_999));
    expectPollSubmit(context, 0);
    act(() => vi.advanceTimersByTime(1));
    expectPollSubmit(context, 1);
    act(() => vi.advanceTimersByTime(10_000));
    expectPollSubmit(context, 2);
  });

  it("polls faster once the wallet has picked the request up (default 3s)", () => {
    const context = renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "STARTED" }),
    );
    act(() => vi.advanceTimersByTime(3_000));
    expectPollSubmit(context, 1);
  });

  it("keeps polling while verifying and on VERIFIED so the step can complete", () => {
    const context = renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "VERIFIED" }),
    );
    act(() => vi.advanceTimersByTime(3_000));
    expectPollSubmit(context, 1);
  });

  it("uses the component's configured intervals and the server override", () => {
    const context = renderQr(
      makeComponent({ pollInterval: 4, activePollInterval: 1 }),
    );
    act(() => vi.advanceTimersByTime(4_000));
    expectPollSubmit(context, 1);
    cleanup();

    const overridden = renderQr(
      makeComponent({ pollInterval: 4 }),
      makeContext({ [QR_DATA_KEYS.pollInterval]: 2 }),
    );
    act(() => vi.advanceTimersByTime(2_000));
    expectPollSubmit(overridden, 1);
  });

  it("does not poll while a submit is already in flight or without onSubmit", () => {
    const loading = renderQr(makeComponent(), makeContext({}, { isLoading: true }));
    act(() => vi.advanceTimersByTime(30_000));
    expectPollSubmit(loading, 0);
    cleanup();
    renderQr(makeComponent(), makeContext({}, { onSubmit: undefined }));
    act(() => vi.advanceTimersByTime(30_000));
  });

  it("uses the component id as the poll action when no action ref is configured", () => {
    const context = renderQr(makeComponent({ action: undefined }));
    act(() => vi.advanceTimersByTime(10_000));
    expect(context.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ id: "wallet_qr" }),
      {},
      true,
    );
  });

  it("highlights the countdown once fewer than 30 seconds remain", () => {
    renderQr(makeComponent(), makeContext({ openid4vpExpiresIn: 31 }));
    const countdown = () => screen.getByTestId("qr-code-countdown");
    expect(countdown()).toHaveTextContent("00:31");
    expect(countdown()).not.toHaveClass("qr-code-countdown--warning");
    act(() => vi.advanceTimersByTime(1_000));
    expect(countdown()).toHaveTextContent("00:30");
    expect(countdown()).not.toHaveClass("qr-code-countdown--warning");
    act(() => vi.advanceTimersByTime(1_000));
    expect(countdown()).toHaveTextContent("00:29");
    expect(countdown()).toHaveClass("qr-code-countdown--warning");
    expect(countdown().getAttribute("data-expiring")).toBe("true");
  });

  it("counts down every second, expires locally and stops polling", () => {
    const context = renderQr(
      makeComponent(),
      makeContext({ openid4vpExpiresIn: 3 }),
    );
    expect(screen.getByTestId("qr-code-countdown")).toHaveTextContent("00:03");
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByTestId("qr-code-countdown")).toHaveTextContent("00:02");
    act(() => vi.advanceTimersByTime(2_000));
    expect(screenOf()).toBe("expired");
    expect(statusOf()).toBe(OpenId4VpStatus.EXPIRED);
    act(() => vi.advanceTimersByTime(30_000));
    expectPollSubmit(context, 0);
  });

  it("keeps the relative countdown anchored across re-renders of the same request", () => {
    const { rerender } = render(
      <QrCodeComponent
        component={makeComponent()}
        context={makeContext({ openid4vpExpiresIn: 60 })}
      />,
    );
    act(() => vi.advanceTimersByTime(10_000));
    rerender(
      <QrCodeComponent
        component={makeComponent()}
        context={makeContext({ openid4vpExpiresIn: 60 })}
      />,
    );
    act(() => vi.advanceTimersByTime(1_000));
    expect(screen.getByTestId("qr-code-countdown")).toHaveTextContent("00:49");
  });

  it("stops the countdown once the QR was scanned: a STARTED request never expires locally", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "STARTED", openid4vpExpiresIn: 1 }),
    );
    act(() => vi.advanceTimersByTime(5_000));
    expect(screenOf()).toBe("scanned");
    expect(statusOf()).toBe(OpenId4VpStatus.STARTED);
  });

  it("does not expire a request whose response was already received", () => {
    renderQr(
      makeComponent(),
      makeContext({ [QR_DATA_KEYS.status]: "RECEIVED", openid4vpExpiresIn: 1 }),
    );
    act(() => vi.advanceTimersByTime(5_000));
    expect(screenOf()).toBe("received");
  });
});

describe("QrCodeRenderer", () => {
  it("wraps QrCodeComponent in a qr-code-renderer div", () => {
    const element = QrCodeRenderer(makeComponent(), makeContext());
    render(element);
    expect(document.querySelector(".qr-code-renderer")).not.toBeNull();
    expect(screen.getByTestId("qr-code-component")).toBeInTheDocument();
  });
});
