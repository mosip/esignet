import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, fireEvent, act } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import UserCodePage from "../../pages/UserCodePage";
import {
  InvalidResponseCodeError,
  fetchUserCode,
  readResponseCode,
} from "../../services/user-code.service";

vi.mock("../../services/user-code.service", async (importOriginal) => {
  const original =
    await importOriginal<typeof import("../../services/user-code.service")>();
  return {
    ...original,
    fetchUserCode: vi.fn(),
    readResponseCode: vi.fn(),
  };
});

const mockedFetch = vi.mocked(fetchUserCode);
const mockedRead = vi.mocked(readResponseCode);

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <UserCodePage />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  mockedRead.mockReturnValue("rc-123");
});
afterEach(() => {
  vi.useRealTimers();
});

describe("UserCodePage (Code Page)", () => {
  it("shows the invalid-link message when the URL carries no response code", () => {
    mockedRead.mockReturnValue("");
    renderPage();
    expect(screen.getByTestId("user-code-page-invalid")).toHaveTextContent(
      "This link is no longer valid",
    );
    expect(mockedFetch).not.toHaveBeenCalled();
  });

  it("shows a loading state while the code is being fetched", () => {
    mockedFetch.mockReturnValue(new Promise(() => undefined));
    renderPage();
    expect(screen.getByTestId("user-code-page-loading")).toHaveTextContent(
      "Fetching your code…",
    );
    expect(mockedFetch).toHaveBeenCalledWith("rc-123", "");
  });

  it("shows the code read-only, without an expiry, with a Copy code button and the how-to steps", async () => {
    mockedFetch.mockResolvedValue({
      completed: false,
      userCode: "K7M4QX",
      expiresAt: Date.now() + 60_000,
      clientName: "FynTel Telecom",
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    renderPage();

    await waitFor(() =>
      expect(screen.getByTestId("user-code-page-code")).toBeInTheDocument(),
    );
    expect(screen.getByText("Your login code")).toBeInTheDocument();
    expect(
      screen.getByText("Use this code to finish logging in to FynTel Telecom."),
    ).toBeInTheDocument();
    const boxes = Array.from(
      document.querySelectorAll<HTMLInputElement>("input.user-code__box"),
    );
    expect(boxes.map((b) => b.value).join("")).toBe("K7M4QX");
    expect(boxes[0]).toHaveAttribute("readonly");
    expect(screen.getByTestId("user-code-divider")).toBeInTheDocument();
    expect(screen.queryByTestId("user-code-expiry")).toBeNull();

    const how = screen.getByTestId("user-code-page-how");
    expect(how).toHaveTextContent("How to use it");
    expect(how.querySelectorAll("li")).toHaveLength(3);
    expect(how).toHaveTextContent("Copy the code.");
    expect(how).toHaveTextContent(
      "Go back to the eSignet page where you started logging in.",
    );
    expect(how).toHaveTextContent("Paste or type the code, then click Verify.");
    expect(how).toHaveTextContent("Never share this code with anyone.");

    const copy = screen.getByTestId("user-code-page-copy");
    expect(copy).toHaveTextContent("Copy code");
    expect(copy).not.toHaveClass("user-code-page__copy--done");
    await act(async () => {
      fireEvent.click(copy);
    });
    expect(writeText).toHaveBeenCalledWith("K7M4QX");
    await waitFor(() => expect(copy).toHaveTextContent("Copied"));
    expect(copy).toHaveClass("user-code-page__copy--done");
    expect(copy).toHaveAttribute("data-copied", "true");
  });

  it("keeps the code visible when the clipboard is unavailable", async () => {
    mockedFetch.mockResolvedValue({ completed: false, userCode: "K7M4QX" });
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
    });
    renderPage();
    await waitFor(() =>
      expect(screen.getByTestId("user-code-page-copy")).toBeInTheDocument(),
    );
    await act(async () => {
      fireEvent.click(screen.getByTestId("user-code-page-copy"));
    });
    const copy = screen.getByTestId("user-code-page-copy");
    expect(copy).toHaveTextContent("Copy code");
    expect(copy).not.toHaveClass("user-code-page__copy--done");
  });

  it("renders an unusual code length as plain text", async () => {
    mockedFetch.mockResolvedValue({ completed: false, userCode: "ABCDEFG" });
    renderPage();
    await waitFor(() =>
      expect(screen.getByTestId("user-code-page-plain")).toHaveTextContent(
        "ABCDEFG",
      ),
    );
    expect(document.querySelector("input.user-code__box")).toBeNull();
    // No relying party name from the server: the generic line.
    expect(
      screen.getByText("Use this code to finish logging in."),
    ).toBeInTheDocument();
  });

  it("shows the invalid-link message when the server rejects the response code", async () => {
    mockedFetch.mockRejectedValue(new InvalidResponseCodeError(410));
    renderPage();
    await waitFor(() =>
      expect(screen.getByTestId("user-code-page-invalid")).toBeInTheDocument(),
    );
    expect(
      screen.getByText(/invalid, has expired or was already used/),
    ).toBeInTheDocument();
  });

  it("shows a generic error for anything else", async () => {
    mockedFetch.mockRejectedValue(new Error("boom"));
    renderPage();
    await waitFor(() =>
      expect(screen.getByTestId("user-code-page-error")).toHaveTextContent(
        "Something went wrong",
      ),
    );
  });

  it("shows the translated completion page and attempts to close after three seconds", async () => {
    vi.useFakeTimers();
    const close = vi.spyOn(window, "close").mockImplementation(() => {});
    mockedFetch.mockResolvedValue({ completed: true, userCode: "" });

    renderPage();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(screen.getByTestId("user-code-page-completed")).toHaveTextContent(
      "VC Verification Completed",
    );
    expect(
      screen.getByTestId("user-code-page-completed").closest(".user-code-page__card"),
    ).toHaveClass("user-code-page__card--completed");
    expect(
      document.querySelector(".user-code-page__decoration--top"),
    ).toBeInTheDocument();
    expect(
      document.querySelector(".user-code-page__esignet-logo"),
    ).toBeInTheDocument();
    expect(screen.getByTestId("user-code-page-completed")).toHaveTextContent(
      "Please go back to the eSignet tab where you started the transaction to provide your consent and complete the transaction.",
    );
    expect(screen.getByTestId("user-code-page-completed")).toHaveTextContent(
      "This tab will automatically close in 3",
    );

    await act(async () => {
      vi.advanceTimersByTime(3000);
    });

    expect(close).toHaveBeenCalledOnce();
    expect(screen.getByTestId("user-code-page-completed")).toHaveTextContent(
      "If this tab does not close automatically, close it and return to the eSignet tab.",
    );
    close.mockRestore();
  });

  it("does not start the auto-close countdown for the cross-device code page", async () => {
    vi.useFakeTimers();
    const close = vi.spyOn(window, "close").mockImplementation(() => {});
    mockedFetch.mockResolvedValue({ completed: false, userCode: "K7M4QX" });

    renderPage();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    await act(async () => {
      vi.advanceTimersByTime(5000);
    });

    expect(screen.getByTestId("user-code-page-code")).toBeInTheDocument();
    expect(close).not.toHaveBeenCalled();
    close.mockRestore();
  });
});
