import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, fireEvent, act, cleanup } from "@testing-library/react";

import UserCodeInput from "../../components/UserCodeComponent/UserCodeInput";
import {
  normalizeUserCodeLength,
  normalizeUserCodeMode,
  sanitizeUserCode,
} from "../../components/UserCodeComponent/userCode";

const boxes = () =>
  Array.from(
    document.querySelectorAll<HTMLInputElement>("input.user-code__box"),
  );
const box = (i: number) =>
  screen.getByTestId(`user-code-box-${i}`) as HTMLInputElement;
const values = () => boxes().map((b) => b.value).join("");

afterEach(() => {
  vi.useRealTimers();
});

describe("userCode helpers", () => {
  it("normalises the length to 4, 6 or 8", () => {
    expect(normalizeUserCodeLength(4)).toBe(4);
    expect(normalizeUserCodeLength("8")).toBe(8);
    expect(normalizeUserCodeLength(5)).toBe(6);
    expect(normalizeUserCodeLength(undefined)).toBe(6);
    expect(normalizeUserCodeLength("abc")).toBe(6);
  });

  it("normalises the mode", () => {
    expect(normalizeUserCodeMode("numeric")).toBe("numeric");
    expect(normalizeUserCodeMode(" NUMERIC ")).toBe("numeric");
    expect(normalizeUserCodeMode("alphanumeric")).toBe("alphanumeric");
    expect(normalizeUserCodeMode(undefined)).toBe("alphanumeric");
  });

  it("sanitises input per mode and length", () => {
    expect(sanitizeUserCode("ab-12 cd", "alphanumeric", 6)).toBe("AB12CD");
    expect(sanitizeUserCode("ab-12 cd", "numeric", 6)).toBe("12");
    expect(sanitizeUserCode("abcdefgh", "alphanumeric", 4)).toBe("ABCD");
  });
});

describe("UserCodeInput — layout", () => {
  it("renders 6 alphanumeric boxes with a divider by default", () => {
    render(<UserCodeInput />);
    expect(boxes()).toHaveLength(6);
    expect(screen.getByTestId("user-code")).toHaveAttribute("data-length", "6");
    expect(screen.getByTestId("user-code")).toHaveAttribute(
      "data-mode",
      "alphanumeric",
    );
    expect(screen.getByTestId("user-code-divider")).toBeInTheDocument();
    expect(box(0)).toHaveAttribute("inputmode", "text");
    expect(box(0)).toHaveAttribute("autocomplete", "one-time-code");
    expect(box(1)).toHaveAttribute("autocomplete", "off");
    // the divider sits between the two halves
    const children = Array.from(
      document.querySelector(".user-code__boxes")!.children,
    );
    expect(children[3]).toHaveClass("user-code__divider");
  });

  it("supports 4 and 8 boxes, numeric mode and no divider", () => {
    render(<UserCodeInput length={4} mode="numeric" showDivider={false} />);
    expect(boxes()).toHaveLength(4);
    expect(screen.queryByTestId("user-code-divider")).toBeNull();
    expect(box(0)).toHaveAttribute("inputmode", "numeric");
    expect(box(0)).toHaveAttribute("pattern", "[0-9]*");
  });

  it("coerces an unsupported length to 6", () => {
    render(<UserCodeInput length={5} />);
    expect(boxes()).toHaveLength(6);
  });

  it("shows an error message, marks the boxes invalid, and shows the hint pill", () => {
    render(<UserCodeInput id="code" error="Incorrect code" hint="1 attempt left" />);
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "Incorrect code",
    );
    expect(screen.getByTestId("user-code-hint")).toHaveTextContent(
      "1 attempt left",
    );
    expect(box(0)).toHaveAttribute("aria-invalid", "true");
    expect(box(0)).toHaveClass("user-code__box--error");
    expect(document.querySelector(".user-code__boxes")).toHaveAttribute(
      "aria-describedby",
      "code-error",
    );
  });
});

describe("UserCodeInput — editing", () => {
  it("fills boxes as the user types and moves focus forward", () => {
    const onChange = vi.fn();
    const onComplete = vi.fn();
    render(<UserCodeInput onChange={onChange} onComplete={onComplete} autoFocus />);

    fireEvent.change(box(0), { target: { value: "a" } });
    expect(values()).toBe("A");
    expect(onChange).toHaveBeenLastCalledWith("A");
    expect(document.activeElement).toBe(box(1));

    fireEvent.change(box(1), { target: { value: "7" } });
    expect(values()).toBe("A7");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("drops characters the mode does not allow and says so until a valid one is typed", () => {
    const onChange = vi.fn();
    render(<UserCodeInput mode="numeric" onChange={onChange} />);
    expect(screen.queryByTestId("user-code-error")).toBeNull();

    fireEvent.change(box(0), { target: { value: "x" } });
    expect(values()).toBe("");
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "Use numbers only.",
    );
    expect(box(0)).not.toHaveClass("user-code__box--error");

    fireEvent.change(box(0), { target: { value: "4" } });
    expect(values()).toBe("4");
    expect(screen.queryByTestId("user-code-error")).toBeNull();
  });

  it("uses the configured invalid-character text and the alphanumeric default", () => {
    render(<UserCodeInput invalidCharLabel="Nope" />);
    fireEvent.change(box(0), { target: { value: "-" } });
    expect(screen.getByTestId("user-code-error")).toHaveTextContent("Nope");
    cleanup();
    render(<UserCodeInput id="second" />);
    fireEvent.change(box(0), { target: { value: "-" } });
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "Use letters and numbers only.",
    );
  });

  it("spreads a pasted code over the boxes and reports completion", () => {
    const onChange = vi.fn();
    const onComplete = vi.fn();
    render(<UserCodeInput onChange={onChange} onComplete={onComplete} />);

    fireEvent.paste(box(0), {
      clipboardData: { getData: () => "ab12-cd99" },
    });

    expect(values()).toBe("AB12CD");
    expect(onChange).toHaveBeenLastCalledWith("AB12CD");
    expect(onComplete).toHaveBeenCalledWith("AB12CD");
    expect(document.activeElement).toBe(box(5));
    expect(screen.queryByTestId("user-code-error")).toBeNull();
  });

  it("flags a paste that contained disallowed characters", () => {
    render(<UserCodeInput mode="numeric" />);
    fireEvent.paste(box(0), { clipboardData: { getData: () => "12ab34" } });
    expect(values()).toBe("1234");
    expect(screen.getByTestId("user-code-error")).toHaveTextContent(
      "Use numbers only.",
    );
    fireEvent.paste(box(0), { clipboardData: { getData: () => "!!" } });
    expect(values()).toBe("1234");
  });

  it("spreads an autofilled value that lands in one box", () => {
    render(<UserCodeInput />);
    fireEvent.change(box(0), { target: { value: "123456" } });
    expect(values()).toBe("123456");
  });

  it("replaces the character of a filled box", () => {
    render(<UserCodeInput defaultValue="ABCDEF" />);
    fireEvent.change(box(2), { target: { value: "9" } });
    expect(values()).toBe("AB9DEF");
  });

  it("deletes with Backspace and steps back on an empty box", () => {
    const onChange = vi.fn();
    render(<UserCodeInput defaultValue="AB" onChange={onChange} />);

    fireEvent.change(box(1), { target: { value: "" } });
    expect(values()).toBe("A");
    expect(onChange).toHaveBeenLastCalledWith("A");

    box(1).focus();
    fireEvent.keyDown(box(1), { key: "Backspace" });
    expect(values()).toBe("");
    expect(document.activeElement).toBe(box(0));
  });

  it("moves focus with the arrow keys", () => {
    render(<UserCodeInput defaultValue="ABC" />);
    box(1).focus();
    fireEvent.keyDown(box(1), { key: "ArrowRight" });
    expect(document.activeElement).toBe(box(2));
    fireEvent.keyDown(box(2), { key: "ArrowLeft" });
    expect(document.activeElement).toBe(box(1));
    fireEvent.keyDown(box(1), { key: "Enter" });
    expect(document.activeElement).toBe(box(1));
  });

  it("renders a controlled value and reports edits without changing on its own", () => {
    const onChange = vi.fn();
    const { rerender } = render(
      <UserCodeInput value="ab12" onChange={onChange} />,
    );
    expect(values()).toBe("AB12");
    fireEvent.change(box(4), { target: { value: "c" } });
    expect(onChange).toHaveBeenCalledWith("AB12C");
    expect(values()).toBe("AB12");
    rerender(<UserCodeInput value="AB12C" onChange={onChange} />);
    expect(values()).toBe("AB12C");
  });

  it("ignores every edit while disabled but looks the same", () => {
    const onChange = vi.fn();
    render(<UserCodeInput value="ABC123" disabled onChange={onChange} autoFocus />);

    expect(values()).toBe("ABC123");
    expect(box(0)).toHaveAttribute("readonly");
    expect(box(0)).toHaveAttribute("aria-disabled", "true");
    expect(box(0)).toHaveAttribute("tabindex", "-1");
    expect(box(0)).not.toBeDisabled();
    expect(document.activeElement).not.toBe(box(0));

    fireEvent.change(box(0), { target: { value: "z" } });
    fireEvent.change(box(0), { target: { value: "-" } });
    fireEvent.keyDown(box(1), { key: "Backspace" });
    fireEvent.paste(box(0), { clipboardData: { getData: () => "ZZZZZZ" } });
    expect(onChange).not.toHaveBeenCalled();
    expect(values()).toBe("ABC123");
    expect(screen.queryByTestId("user-code-error")).toBeNull();
  });
});

describe("UserCodeInput — expiry", () => {
  it("shows a mm:ss countdown with the label and fires onExpire once when it reaches zero", () => {
    vi.useFakeTimers();
    const onExpire = vi.fn();
    render(
      <UserCodeInput
        expiresAtMs={Date.now() + 2_000}
        onExpire={onExpire}
        expiresInLabel="left"
        expiredLabel="gone"
      />,
    );
    const expiry = () => screen.getByTestId("user-code-expiry");
    expect(expiry()).toHaveTextContent("left 00:02");
    expect(expiry().querySelector("strong")).toHaveTextContent("00:02");
    expect(expiry()).toHaveClass("user-code__expiry--warning");
    act(() => vi.advanceTimersByTime(1_000));
    expect(expiry()).toHaveTextContent("left 00:01");
    act(() => vi.advanceTimersByTime(2_000));
    expect(expiry()).toHaveTextContent("gone");
    expect(expiry()).toHaveClass("user-code__expiry--expired");
    expect(expiry()).not.toHaveClass("user-code__expiry--warning");
    act(() => vi.advanceTimersByTime(5_000));
    expect(onExpire).toHaveBeenCalledTimes(1);
  });

  it("highlights the countdown once fewer than 30 seconds remain", () => {
    vi.useFakeTimers();
    render(<UserCodeInput expiresAtMs={Date.now() + 31_000} />);
    const expiry = () => screen.getByTestId("user-code-expiry");
    expect(expiry()).toHaveTextContent("00:31");
    expect(expiry()).not.toHaveClass("user-code__expiry--warning");
    act(() => vi.advanceTimersByTime(1_000));
    expect(expiry()).toHaveTextContent("00:30");
    expect(expiry()).not.toHaveClass("user-code__expiry--warning");
    act(() => vi.advanceTimersByTime(1_000));
    expect(expiry()).toHaveTextContent("00:29");
    expect(expiry()).toHaveClass("user-code__expiry--warning");
    expect(expiry().getAttribute("data-expiring")).toBe("true");
  });

  it("takes a custom warning threshold", () => {
    render(<UserCodeInput expiresAtMs={Date.now() + 20_000} expiryWarningSec={10} />);
    expect(screen.getByTestId("user-code-expiry")).not.toHaveClass(
      "user-code__expiry--warning",
    );
  });

  it("renders the hint pill under the countdown", () => {
    render(
      <UserCodeInput
        expiresAtMs={Date.now() + 60_000}
        error="Incorrect code"
        hint="1 attempt left"
      />,
    );
    const error = screen.getByTestId("user-code-error");
    const expiry = screen.getByTestId("user-code-expiry");
    const hint = screen.getByTestId("user-code-hint");
    expect(
      error.compareDocumentPosition(expiry) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      expiry.compareDocumentPosition(hint) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("hides the expiry when asked to, or when there is none", () => {
    render(<UserCodeInput expiresAtMs={Date.now() + 60_000} showExpiry={false} />);
    expect(screen.queryByTestId("user-code-expiry")).toBeNull();
    render(<UserCodeInput />);
    expect(screen.queryByTestId("user-code-expiry")).toBeNull();
  });

  it("uses the English defaults for the expiry text", () => {
    render(<UserCodeInput expiresAtMs={Date.now() + 90_000} />);
    expect(screen.getByTestId("user-code-expiry")).toHaveTextContent(
      "Code expires in 01:30",
    );
  });
});
