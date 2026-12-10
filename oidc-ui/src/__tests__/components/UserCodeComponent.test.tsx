import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, act, cleanup } from "@testing-library/react";

import UserCodeComponent from "../../components/UserCodeComponent/UserCodeComponent";
import UserCodeRenderer from "../../components/UserCodeComponent/UserCodeRenderer";
import {
  DEFAULT_RESTART_ACTION,
  USER_CODE_DATA_KEYS,
  parseFlag,
  resetUserCodeExpiryAnchors,
  resolveUserCodeConfig,
  type UserCodeFlowComponent,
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

function makeComponent(
  overrides: Partial<UserCodeFlowComponent> = {},
): UserCodeFlowComponent {
  return {
    id: "user_code_input",
    ref: "user_code",
    type: "USER_CODE",
    ...overrides,
  } as UserCodeFlowComponent;
}

function makeContext(
  overrides: Partial<ComponentRenderContext> = {},
): ComponentRenderContext {
  return {
    onSubmit: vi.fn(),
    onInputChange: vi.fn(),
    expireStep: vi.fn(),
    formValues: {},
    formErrors: {},
    touchedFields: {},
    resetForm: vi.fn(),
    isLoading: false,
    additionalData: {},
    ...overrides,
  } as unknown as ComponentRenderContext;
}

const boxes = () =>
  Array.from(
    document.querySelectorAll<HTMLInputElement>("input.user-code__box"),
  );

beforeEach(() => {
  vi.clearAllMocks();
  resetUserCodeExpiryAnchors();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("UserCodeModel", () => {
  it("parses yaml flags", () => {
    expect(parseFlag(true, false)).toBe(true);
    expect(parseFlag("false", true)).toBe(false);
    expect(parseFlag(" TRUE ", false)).toBe(true);
    expect(parseFlag("maybe", true)).toBe(true);
    expect(parseFlag(undefined, false)).toBe(false);
  });

  it("applies the defaults", () => {
    expect(resolveUserCodeConfig(makeComponent())).toEqual({
      length: 6,
      showDivider: true,
      mode: "alphanumeric",
      disabled: false,
      prefill: "",
      showExpiry: true,
      expiresAtMs: null,
      serverError: false,
      attemptsLeft: null,
      validitySecs: null,
      restartAction: DEFAULT_RESTART_ACTION,
    });
  });

  it("reads every option, also when yaml hands over strings", () => {
    const config = resolveUserCodeConfig(
      makeComponent({
        length: "8",
        showDivider: "false",
        inputMode: "numeric",
        disabled: "true",
        value: " 1234 ",
        showExpiry: "false",
        restartAction: "restart_wallet",
        validitySource: "codeValidity",
      }),
      {
        [USER_CODE_DATA_KEYS.error]: "INVALID",
        [USER_CODE_DATA_KEYS.attemptsLeft]: "1",
        codeValidity: "90",
      },
    );
    expect(config).toMatchObject({
      length: 8,
      showDivider: false,
      mode: "numeric",
      disabled: true,
      prefill: "1234",
      showExpiry: false,
      serverError: true,
      attemptsLeft: 1,
      validitySecs: 90,
      restartAction: "restart_wallet",
    });
  });

  it("resolves an absolute expiry, a custom source and an anchored relative expiry", () => {
    expect(
      resolveUserCodeConfig(makeComponent(), {
        [USER_CODE_DATA_KEYS.expiresAt]: "1700000000000",
      }).expiresAtMs,
    ).toBe(1_700_000_000_000);
    expect(
      resolveUserCodeConfig(makeComponent({ expiresAtSource: "codeExpiry" }), {
        codeExpiry: 1_700_000_000,
      }).expiresAtMs,
    ).toBe(1_700_000_000_000);

    const first = resolveUserCodeConfig(
      makeComponent(),
      { [USER_CODE_DATA_KEYS.expiresIn]: 60 },
      1_000,
    ).expiresAtMs;
    const later = resolveUserCodeConfig(
      makeComponent(),
      { [USER_CODE_DATA_KEYS.expiresIn]: 60 },
      31_000,
    ).expiresAtMs;
    expect(first).toBe(61_000);
    expect(later).toBe(61_000);
  });
});

describe("UserCodeComponent", () => {
  it("renders the title, the description and six boxes, and reports edits under the field ref", () => {
    const context = makeContext();
    render(<UserCodeComponent component={makeComponent()} context={context} />);

    expect(screen.getByText("user_code.title")).toBeInTheDocument();
    expect(screen.getByText("user_code.desc|length=6")).toBeInTheDocument();
    expect(boxes()).toHaveLength(6);
    expect(document.activeElement).toBe(boxes()[0]);

    fireEvent.change(boxes()[0], { target: { value: "k" } });
    expect(context.onInputChange).toHaveBeenCalledWith("user_code", "K");
  });

  it("renders the value the form holds", () => {
    const context = makeContext({ formValues: { user_code: "AB12" } });
    render(<UserCodeComponent component={makeComponent()} context={context} />);
    expect(boxes().map((b) => b.value).join("")).toBe("AB12");
  });

  it("pushes a prefilled value into the form once", () => {
    const context = makeContext();
    const { rerender } = render(
      <UserCodeComponent
        component={makeComponent({ value: "QWERTY" })}
        context={context}
      />,
    );
    expect(context.onInputChange).toHaveBeenCalledTimes(1);
    expect(context.onInputChange).toHaveBeenCalledWith("user_code", "QWERTY");
    expect(boxes().map((b) => b.value).join("")).toBe("QWERTY");

    rerender(
      <UserCodeComponent
        component={makeComponent({ value: "QWERTY" })}
        context={makeContext({
          onInputChange: context.onInputChange,
          formValues: { user_code: "QWERTY" },
        })}
      />,
    );
    expect(context.onInputChange).toHaveBeenCalledTimes(1);
  });

  it("uses the component label and honours its options", () => {
    render(
      <UserCodeComponent
        component={makeComponent({
          label: "custom.title",
          length: 4,
          inputMode: "numeric",
          showDivider: false,
          disabled: true,
          value: "1234",
        })}
        context={makeContext()}
      />,
    );
    expect(screen.getByText("custom.title")).toBeInTheDocument();
    expect(screen.getByText("user_code.desc|length=4")).toBeInTheDocument();
    expect(boxes()).toHaveLength(4);
    expect(screen.queryByTestId("user-code-divider")).toBeNull();
    expect(boxes()[0]).toHaveAttribute("readonly");
    expect(boxes()[0]).toHaveAttribute("inputmode", "numeric");
  });

  it("shows the translated invalid-character message per mode", () => {
    render(<UserCodeComponent component={makeComponent()} context={makeContext()} />);
    fireEvent.change(boxes()[0], { target: { value: "-" } });
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "user_code.invalid_char",
    );
  });

  it("shows the form error for the field", () => {
    render(
      <UserCodeComponent
        component={makeComponent()}
        context={makeContext({ formErrors: { user_code: "Incorrect code" } })}
      />,
    );
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "Incorrect code",
    );
  });

  it("shows the server's mismatch error with the attempts pill and clears the rejected value", () => {
    const context = makeContext({
      formValues: { user_code: "ZZZZZZ" },
      additionalData: {
        [USER_CODE_DATA_KEYS.error]: "INVALID",
        [USER_CODE_DATA_KEYS.attemptsLeft]: "1",
      },
    });
    render(<UserCodeComponent component={makeComponent()} context={context} />);

    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "user_code.mismatch",
    );
    expect(screen.getByTestId("user-code-hint")).toHaveTextContent(
      "user_code.attempt_left_one",
    );
    expect(boxes()[0]).toHaveClass("user-code__box--error");
    expect(context.resetForm).toHaveBeenCalledTimes(1);
  });

  it("pluralises the attempts pill and does not reset an already empty form", () => {
    const context = makeContext({
      additionalData: {
        [USER_CODE_DATA_KEYS.error]: "INVALID",
        [USER_CODE_DATA_KEYS.attemptsLeft]: 2,
      },
    });
    render(<UserCodeComponent component={makeComponent()} context={context} />);
    expect(screen.getByTestId("user-code-hint")).toHaveTextContent(
      "user_code.attempts_left_other|count=2",
    );
    expect(context.resetForm).not.toHaveBeenCalled();
  });

  it("shows the translated countdown and switches to the expired screen when it runs out", () => {
    vi.useFakeTimers();
    const context = makeContext({
      additionalData: {
        [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 2_000,
        [USER_CODE_DATA_KEYS.validitySecs]: 120,
      },
    });
    render(<UserCodeComponent component={makeComponent()} context={context} />);

    expect(screen.getByTestId("user-code-expiry")).toHaveTextContent(
      "user_code.expires_in 00:02",
    );
    act(() => vi.advanceTimersByTime(3_000));

    const expired = screen.getByTestId("user-code-expired");
    expect(expired).toHaveTextContent("user_code.expired_title");
    expect(expired).toHaveTextContent("user_code.expired_desc_minutes|count=2");
    expect(boxes()).toHaveLength(0);
    expect(context.expireStep).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("user-code-restart-button"));
    expect(context.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ id: DEFAULT_RESTART_ACTION }),
      {},
      true,
    );
  });

  it("submits the configured restart action and hides the button without onSubmit", () => {
    vi.useFakeTimers();
    const context = makeContext({
      additionalData: { [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 1_000 },
    });
    render(
      <UserCodeComponent
        component={makeComponent({ restartAction: "restart_wallet" })}
        context={context}
      />,
    );
    act(() => vi.advanceTimersByTime(2_000));
    fireEvent.click(screen.getByTestId("user-code-restart-button"));
    expect(context.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ id: "restart_wallet" }),
      {},
      true,
    );

    render(
      <UserCodeComponent
        component={makeComponent({ id: "other" })}
        context={makeContext({
          onSubmit: undefined,
          additionalData: { [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 1_000 },
        })}
      />,
    );
    act(() => vi.advanceTimersByTime(2_000));
    expect(screen.getAllByTestId("user-code-expired")).toHaveLength(2);
    expect(screen.getAllByTestId("user-code-restart-button")).toHaveLength(1);
  });

  it("words the expired description from the published code lifetime", () => {
    vi.useFakeTimers();
    const expiredDescFor = (validity?: number) => {
      cleanup();
      render(
        <UserCodeComponent
          component={makeComponent()}
          context={makeContext({
            additionalData: {
              [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 1_000,
              ...(validity === undefined
                ? {}
                : { [USER_CODE_DATA_KEYS.validitySecs]: validity }),
            },
          })}
        />,
      );
      act(() => vi.advanceTimersByTime(2_000));
      return screen.getByTestId("user-code-expired").textContent ?? "";
    };
    expect(expiredDescFor(60)).toContain("user_code.expired_desc_minute_one");
    expect(expiredDescFor(300)).toContain("user_code.expired_desc_minutes|count=5");
    expect(expiredDescFor(90)).toContain("user_code.expired_desc_seconds|count=90");
    expect(expiredDescFor()).toContain("user_code.expired_desc");
    expect(expiredDescFor()).not.toContain("user_code.expired_desc_");
  });

  it("shows the attempts pill under the countdown before any wrong code", () => {
    render(
      <UserCodeComponent
        component={makeComponent()}
        context={makeContext({
          additionalData: {
            [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 60_000,
            [USER_CODE_DATA_KEYS.attemptsLeft]: 2,
          },
        })}
      />,
    );
    expect(screen.queryByTestId("user-code-error")).toBeNull();
    const hint = screen.getByTestId("user-code-hint");
    expect(hint).toHaveTextContent("user_code.attempts_left_other|count=2");
    const expiry = screen.getByTestId("user-code-expiry");
    expect(
      expiry.compareDocumentPosition(hint) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("flags a form value that holds characters the mode disallows", () => {
    render(
      <UserCodeComponent
        component={makeComponent()}
        context={makeContext({ formValues: { user_code: "AB-C" } })}
      />,
    );
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "user_code.invalid_char",
    );
    cleanup();
    render(
      <UserCodeComponent
        component={makeComponent({ inputMode: "numeric" })}
        context={makeContext({ formValues: { user_code: "12A4" } })}
      />,
    );
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "user_code.invalid_char_numeric",
    );
    cleanup();
    render(
      <UserCodeComponent
        component={makeComponent()}
        context={makeContext({ formValues: { user_code: "ab12" } })}
      />,
    );
    expect(screen.queryByTestId("user-code-error")).toBeNull();
  });

  it("hides the expiry when the component says so", () => {
    render(
      <UserCodeComponent
        component={makeComponent({ showExpiry: false })}
        context={makeContext({
          additionalData: { [USER_CODE_DATA_KEYS.expiresAt]: Date.now() + 60_000 },
        })}
      />,
    );
    expect(screen.queryByTestId("user-code-expiry")).toBeNull();
  });

  it("falls back to the component id when there is no ref", () => {
    const context = makeContext();
    render(
      <UserCodeComponent
        component={makeComponent({ ref: undefined })}
        context={context}
      />,
    );
    fireEvent.change(boxes()[0], { target: { value: "1" } });
    expect(context.onInputChange).toHaveBeenCalledWith("user_code_input", "1");
  });
});

describe("UserCodeRenderer", () => {
  it("wraps UserCodeComponent in a user-code-renderer div", () => {
    render(UserCodeRenderer(makeComponent(), makeContext()));
    expect(document.querySelector(".user-code-renderer")).not.toBeNull();
    expect(screen.getByTestId("user-code-component")).toBeInTheDocument();
  });
});
