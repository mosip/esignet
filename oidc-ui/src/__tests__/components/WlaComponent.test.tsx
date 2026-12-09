import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import React from "react";

import WlaComponent from "../../components/WlaComponent/WlaComponent";
import WlaRenderer from "../../components/WlaComponent/WlaRenderer";
import {
  DEFAULT_SUBMIT_ACTION,
  DEFAULT_USER_CODE_IDENTIFIER,
  WLA_DATA_KEYS,
  resolveSubmitAction,
  resolveUserCodeIdentifier,
  resolveWlaPhase,
  toQrCodeComponent,
  toUserCodeComponent,
  type WlaFlowComponent,
} from "../../components/WlaComponent/WlaModel";
import {
  QR_DATA_KEYS,
  resetAutoInitiate,
  resetRelativeExpiryAnchor,
} from "../../components/QrCodeComponent/QrCodeModel";
import {
  USER_CODE_DATA_KEYS,
  resetUserCodeExpiryAnchors,
} from "../../components/UserCodeComponent/UserCodeModel";

import type { ComponentRenderContext } from "@thunderid/react";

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
  QRCodeSVG: (props: { value: string }) =>
    React.createElement("svg", {
      "data-testid": "qr-svg",
      "data-value": props.value,
    }),
}));

const WALLET_URI =
  "openid4vp://authorize?client_id=x509_san_dns%3Aesignet.example&request_uri=https%3A%2F%2Fesignet.example%2Fopenid4vp%2Frequest%3Fstate%3Dabc";

type SubmitMock = ReturnType<typeof vi.fn>;

function makeComponent(
  overrides: Partial<WlaFlowComponent> = {},
): WlaFlowComponent {
  return {
    id: "wallet_login",
    ref: "wallet_login",
    type: "WLA",
    ...overrides,
  } as WlaFlowComponent;
}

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
    additionalData,
    ...overrides,
  } as unknown as ComponentRenderContext;
}

/** additionalData of a step whose QR request exists and is still pending. */
const qrData = () => ({ [QR_DATA_KEYS.walletUri]: WALLET_URI });

/** additionalData once the executor asks for the code shown on the wallet. */
const userCodeData = (extra: Record<string, unknown> = {}) => ({
  [WLA_DATA_KEYS.userCodeRequired]: "true",
  ...extra,
});

const submitButton = () =>
  screen.getByTestId("wla-submit-button") as HTMLButtonElement;

beforeEach(() => {
  vi.clearAllMocks();
  resetAutoInitiate();
  resetRelativeExpiryAnchor();
  resetUserCodeExpiryAnchors();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("WlaModel", () => {
  it("stays in the QR phase until the executor asks for the user code", () => {
    expect(resolveWlaPhase(makeComponent(), {})).toBe("qr");
    expect(resolveWlaPhase(makeComponent(), qrData())).toBe("qr");
    expect(
      resolveWlaPhase(makeComponent(), {
        [WLA_DATA_KEYS.userCodeRequired]: "false",
      }),
    ).toBe("qr");
    expect(resolveWlaPhase(makeComponent(), userCodeData())).toBe("user_code");
    expect(
      resolveWlaPhase(makeComponent(), {
        [WLA_DATA_KEYS.userCodeRequired]: true,
      }),
    ).toBe("user_code");
    expect(
      resolveWlaPhase(makeComponent(), {
        [WLA_DATA_KEYS.userCodeRequired]: " TRUE ",
      }),
    ).toBe("user_code");
  });

  it("reads the phase flag from a configured key", () => {
    const component = makeComponent({ userCodeRequiredSource: "codeStep" });
    expect(resolveWlaPhase(component, userCodeData())).toBe("qr");
    expect(resolveWlaPhase(component, { codeStep: true })).toBe("user_code");
  });

  it("applies the submit defaults and overrides", () => {
    expect(resolveSubmitAction(makeComponent())).toBe(DEFAULT_SUBMIT_ACTION);
    expect(resolveUserCodeIdentifier(makeComponent())).toBe(
      DEFAULT_USER_CODE_IDENTIFIER,
    );
    const custom = makeComponent({
      submitAction: " confirm_code ",
      userCodeIdentifier: "wallet_code",
    });
    expect(resolveSubmitAction(custom)).toBe("confirm_code");
    expect(resolveUserCodeIdentifier(custom)).toBe("wallet_code");
  });

  it("derives the QR_CODE component with the QR options and the poll action", () => {
    const qr = toQrCodeComponent(
      makeComponent({
        action: { ref: "poll_wallet", eventType: "TRIGGER" },
        qrLabel: "wallet.custom_scan",
        userCodeLabel: "user_code.custom_title",
        source: "walletUri",
        size: 240,
        walletName: "Inji",
        walletLogoUrl: "https://example/logo.png",
        appDownloadUri: "https://example/store",
        pollInterval: 5,
        activePollInterval: 2,
        length: 8,
        inputMode: "numeric",
      }),
    );
    expect(qr).toEqual({
      id: "wallet_login",
      ref: "wallet_login",
      type: "QR_CODE",
      action: { ref: "poll_wallet", eventType: "TRIGGER" },
      label: "wallet.custom_scan",
      source: "walletUri",
      size: 240,
      walletName: "Inji",
      walletLogoUrl: "https://example/logo.png",
      appDownloadUri: "https://example/store",
      pollInterval: 5,
      activePollInterval: 2,
    });
    expect(toQrCodeComponent(makeComponent())).toEqual({
      id: "wallet_login",
      ref: "wallet_login",
      type: "QR_CODE",
    });
  });

  it("derives the USER_CODE component keyed on the flow input identifier", () => {
    const userCode = toUserCodeComponent(
      makeComponent({
        qrLabel: "wallet.custom_scan",
        userCodeLabel: "user_code.custom_title",
        size: 240,
        length: 8,
        showDivider: "false",
        inputMode: "numeric",
        disabled: true,
        value: "1234",
        showExpiry: false,
        expiresAtSource: "codeExpiresAt",
        expiresInSource: "codeExpiresIn",
        validitySource: "codeValidity",
        restartAction: "restart_wallet",
      }),
    );
    expect(userCode).toEqual({
      id: "wallet_login",
      ref: "user_code",
      type: "USER_CODE",
      label: "user_code.custom_title",
      length: 8,
      showDivider: "false",
      inputMode: "numeric",
      disabled: true,
      value: "1234",
      showExpiry: false,
      expiresAtSource: "codeExpiresAt",
      expiresInSource: "codeExpiresIn",
      validitySource: "codeValidity",
      restartAction: "restart_wallet",
    });
    expect(
      toUserCodeComponent(makeComponent({ userCodeIdentifier: "wallet_code" }))
        .ref,
    ).toBe("wallet_code");
  });
});

describe("WlaComponent: QR phase", () => {
  it("renders the QR code component and no Verify button", () => {
    render(
      <WlaComponent
        component={makeComponent({ size: 180 })}
        context={makeContext(qrData())}
      />,
    );
    const root = screen.getByTestId("wla-component");
    expect(root.dataset.phase).toBe("qr");
    expect(root.className).toContain("wla--qr");
    expect(screen.getByTestId("qr-code-component").dataset.screen).toBe(
      "waiting",
    );
    expect(screen.getByTestId("qr-svg").dataset.value).toBe(WALLET_URI);
    expect(screen.queryByTestId("user-code-component")).toBeNull();
    expect(screen.queryByTestId("wla-submit-button")).toBeNull();
  });

  it("creates the request on mount through the component's own id", () => {
    const context = makeContext({});
    render(<WlaComponent component={makeComponent()} context={context} />);
    expect(context.onSubmit).toHaveBeenCalledTimes(1);
    const [component, inputs, skipValidation] = (context.onSubmit as SubmitMock)
      .mock.calls[0];
    expect(component.id).toBe("wallet_login");
    expect(inputs).toEqual({});
    expect(skipValidation).toBe(true);
  });

  it("polls through action.ref when the flow declares one", () => {
    const context = makeContext({});
    render(
      <WlaComponent
        component={makeComponent({
          action: { ref: "poll_wallet", eventType: "TRIGGER" },
        })}
        context={context}
      />,
    );
    expect((context.onSubmit as SubmitMock).mock.calls[0][0].id).toBe(
      "poll_wallet",
    );
  });
});

describe("WlaComponent: user-code phase", () => {
  it("swaps the QR for the code boxes once the executor asks for the code", () => {
    render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(userCodeData())}
      />,
    );
    const root = screen.getByTestId("wla-component");
    expect(root.dataset.phase).toBe("user_code");
    expect(root.className).toContain("wla--user_code");
    expect(screen.queryByTestId("qr-code-component")).toBeNull();
    expect(screen.getByTestId("user-code-component")).toBeTruthy();
    expect(screen.getByTestId("user-code").dataset.length).toBe("6");
    expect(submitButton().textContent).toBe("button.verify");
    expect(submitButton().disabled).toBe(true);
  });

  it("does not poll the QR action in the user-code phase", () => {
    const context = makeContext(userCodeData());
    render(<WlaComponent component={makeComponent()} context={context} />);
    expect(context.onSubmit).not.toHaveBeenCalled();
  });

  it("keeps the typed code in the form under the input identifier", () => {
    const context = makeContext(userCodeData());
    render(<WlaComponent component={makeComponent()} context={context} />);
    fireEvent.change(screen.getByTestId("user-code-box-0"), {
      target: { value: "a" },
    });
    expect(context.onInputChange).toHaveBeenCalledWith("user_code", "A");
  });

  it("enables Verify once every box is filled and submits the code", () => {
    const context = makeContext(userCodeData(), {
      formValues: { user_code: "ab12cd" },
    });
    render(<WlaComponent component={makeComponent()} context={context} />);
    expect(submitButton().disabled).toBe(false);
    fireEvent.click(submitButton());
    expect(context.onSubmit).toHaveBeenCalledTimes(1);
    const [component, inputs, skipValidation] = (context.onSubmit as SubmitMock)
      .mock.calls[0];
    expect(component.id).toBe(DEFAULT_SUBMIT_ACTION);
    expect(component.type).toBe("WLA");
    expect(inputs).toEqual({ user_code: "AB12CD" });
    expect(skipValidation).toBe(true);
  });

  it("uses the configured submit action, identifier, label and length", () => {
    const context = makeContext(userCodeData(), {
      formValues: { wallet_code: "1234" },
    });
    render(
      <WlaComponent
        component={makeComponent({
          submitAction: "confirm_code",
          userCodeIdentifier: "wallet_code",
          submitLabel: "button.continue",
          length: 4,
          inputMode: "numeric",
        })}
        context={context}
      />,
    );
    expect(submitButton().textContent).toBe("button.continue");
    expect(screen.getByTestId("user-code").dataset.length).toBe("4");
    fireEvent.click(submitButton());
    const [component, inputs] = (context.onSubmit as SubmitMock).mock.calls[0];
    expect(component.id).toBe("confirm_code");
    expect(inputs).toEqual({ wallet_code: "1234" });
  });

  it("stays disabled while the code is incomplete or a submit is in flight", () => {
    const { rerender } = render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(userCodeData(), {
          formValues: { user_code: "AB12C" },
        })}
      />,
    );
    expect(submitButton().disabled).toBe(true);

    rerender(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(userCodeData(), {
          formValues: { user_code: "AB12CD" },
          isLoading: true,
        })}
      />,
    );
    expect(submitButton().disabled).toBe(true);
  });

  it("submits on Enter inside a box and never lets the SDK form submit", () => {
    const context = makeContext(userCodeData(), {
      formValues: { user_code: "AB12CD" },
    });
    render(<WlaComponent component={makeComponent()} context={context} />);
    const box = screen.getByTestId("user-code-box-5");
    // fireEvent returns false when a handler called preventDefault.
    const notPrevented = fireEvent.keyDown(box, { key: "Enter" });
    expect(notPrevented).toBe(false);
    expect(context.onSubmit).toHaveBeenCalledTimes(1);
    expect((context.onSubmit as SubmitMock).mock.calls[0][0].id).toBe(
      DEFAULT_SUBMIT_ACTION,
    );
  });

  it("ignores Enter while the code is incomplete", () => {
    const context = makeContext(userCodeData(), {
      formValues: { user_code: "AB1" },
    });
    render(<WlaComponent component={makeComponent()} context={context} />);
    fireEvent.keyDown(screen.getByTestId("user-code-box-3"), { key: "Enter" });
    expect(context.onSubmit).not.toHaveBeenCalled();
  });

  it("shows the code countdown and the attempts pill from additionalData", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-01-01T00:00:00Z"));
    render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(
          userCodeData({
            [USER_CODE_DATA_KEYS.expiresIn]: 90,
            [USER_CODE_DATA_KEYS.attemptsLeft]: 2,
          }),
        )}
      />,
    );
    expect(screen.getByTestId("user-code-expiry").textContent).toContain(
      "01:30",
    );
    expect(screen.getByTestId("user-code-hint").textContent).toBe(
      "user_code.attempts_left_other|count=2",
    );
    expect(screen.getByTestId("wla-submit-button")).toBeTruthy();
  });

  it("drops the Verify button with the boxes once the code expired", () => {
    render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(
          userCodeData({
            [USER_CODE_DATA_KEYS.expiresAt]: Date.now() - 1000,
          }),
          { formValues: { user_code: "AB12CD" } },
        )}
      />,
    );
    expect(screen.getByTestId("user-code-expired")).toBeTruthy();
    expect(screen.queryByTestId("wla-submit-button")).toBeNull();
    expect(screen.getByTestId("user-code-restart-button")).toBeTruthy();
  });

  it("shows the wrong-code error the executor reports", () => {
    render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(
          userCodeData({ [USER_CODE_DATA_KEYS.error]: "INVALID" }),
        )}
      />,
    );
    expect(screen.getByTestId("user-code-error").textContent).toContain(
      "user_code.mismatch",
    );
  });

  it("renders no Verify button without onSubmit", () => {
    render(
      <WlaComponent
        component={makeComponent()}
        context={makeContext(userCodeData(), { onSubmit: undefined })}
      />,
    );
    expect(screen.getByTestId("user-code-component")).toBeTruthy();
    expect(screen.queryByTestId("wla-submit-button")).toBeNull();
  });
});

describe("WlaRenderer", () => {
  it("wraps the component in the renderer container", () => {
    const { container } = render(
      <>{WlaRenderer(makeComponent(), makeContext(qrData()))}</>,
    );
    expect(container.querySelector(".wla-renderer")).toBeTruthy();
    expect(screen.getByTestId("wla-component").dataset.phase).toBe("qr");
  });
});
