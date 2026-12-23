import { describe, it, expect, vi } from "vitest";
import { render, screen, waitFor, act } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import LoginPage from "../../pages/LoginPage";

const signInPropsCapture = vi.hoisted(
  () => ({ current: {} as Record<string, unknown> }),
);

vi.mock("@thunderid/react", async () => {
  const React = await import("react");
  return {
    SignIn: (props: Record<string, unknown>) => {
      signInPropsCapture.current = props;
      return React.createElement(
        "div",
        { "data-testid": "sign-in" },
        "SignIn Component",
      );
    },
    I18nContext: React.createContext(null),
  };
});

function renderLoginPage() {
  return render(
    <MemoryRouter>
      <LoginPage />
    </MemoryRouter>,
  );
}

describe("LoginPage", () => {
  it("renders the SignIn component", () => {
    renderLoginPage();
    expect(screen.getByTestId("sign-in")).toBeDefined();
  });

  it("renders the page wrapper div", () => {
    renderLoginPage();
    const wrapper = document.querySelector(".\\!rounded-lg");
    expect(wrapper).not.toBeNull();
  });

  // Guards the #2567 fix: the card must stay fluid up to the SDK's 420px width.
  it("keeps the wrapper fluid with a 420px cap", () => {
    renderLoginPage();
    const wrapper = document.querySelector(".\\!rounded-lg");
    expect(wrapper?.className).toContain("w-full");
    expect(wrapper?.className).toContain("max-w-[420px]");
  });

  it("clears window.onbeforeunload when onSuccess is called", async () => {
    window.onbeforeunload = () => "unsaved changes";

    renderLoginPage();
    await waitFor(() => screen.getByTestId("sign-in"));

    act(() => {
      (signInPropsCapture.current.onSuccess as () => void)();
    });

    expect(window.onbeforeunload).toBeNull();
  });

  it("clears window.onbeforeunload when onError is called", async () => {
    window.onbeforeunload = () => "unsaved changes";

    renderLoginPage();
    await waitFor(() => screen.getByTestId("sign-in"));

    act(() => {
      (signInPropsCapture.current.onError as () => void)();
    });

    expect(window.onbeforeunload).toBeNull();
  });

  it("shows max-attempts exit screen with Retry button on max_auth_attempts_reached", async () => {
    renderLoginPage();
    await waitFor(() => screen.getByTestId("sign-in"));

    act(() => {
      (signInPropsCapture.current.onError as (err: unknown) => void)({
        code: "max_auth_attempts_reached",
        message: "Max Attempts reached. Please try to sign in again.",
      });
    });

    expect(screen.getByTestId("max-attempts-card")).toBeDefined();
    expect(
      screen.getByText("Max Attempts reached. Please try to sign in again."),
    ).toBeDefined();
    expect(screen.getByTestId("max-attempts-retry-button")).toBeDefined();
  });

  it("shows max-attempts exit screen on Maximum OTP attempts reached message", async () => {
    renderLoginPage();
    await waitFor(() => screen.getByTestId("sign-in"));

    act(() => {
      (signInPropsCapture.current.onError as (err: unknown) => void)(
        new Error("Maximum OTP attempts reached"),
      );
    });

    expect(screen.getByTestId("max-attempts-card")).toBeDefined();
  });

  it("keeps SignIn rendered for non-exhaustion errors", async () => {
    renderLoginPage();
    await waitFor(() => screen.getByTestId("sign-in"));

    act(() => {
      (signInPropsCapture.current.onError as (err: unknown) => void)(
        new Error("Invalid credentials"),
      );
    });

    expect(screen.getByTestId("sign-in")).toBeDefined();
    expect(screen.queryByTestId("max-attempts-card")).toBeNull();
  });
});
