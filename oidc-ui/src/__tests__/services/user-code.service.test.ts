import { describe, it, expect, vi, beforeEach } from "vitest";

import {
  InvalidResponseCodeError,
  fetchUserCode,
  readResponseCode,
} from "../../services/user-code.service";
import { ApiService, HttpError } from "../../services/api.service";

vi.mock("../../services/api.service", () => {
  class HttpError extends Error {
    code: number;
    constructor(message: string, code: number) {
      super(message);
      this.code = code;
    }
  }
  return { ApiService: { post: vi.fn() }, HttpError };
});

const mockedPost = vi.mocked(ApiService.post);

beforeEach(() => {
  vi.clearAllMocks();
});

describe("readResponseCode", () => {
  it("reads the code from the query string, the fragment, or nothing", () => {
    expect(
      readResponseCode("https://ui.test/user-code?response_code=abc"),
    ).toBe("abc");
    expect(
      readResponseCode("https://ui.test/user-code#response_code=xyz&x=1"),
    ).toBe("xyz");
    expect(
      readResponseCode(
        "https://ui.test/user-code?response_code=q#response_code=h",
      ),
    ).toBe("q");
    expect(readResponseCode("https://ui.test/user-code")).toBe("");
    expect(readResponseCode("not a url")).toBe("");
  });
});

describe("fetchUserCode", () => {
  it("rejects an empty response code without calling the server", async () => {
    await expect(fetchUserCode("", "abc")).rejects.toBeInstanceOf(
      InvalidResponseCodeError,
    );
    expect(mockedPost).not.toHaveBeenCalled();
  });

  it("calls the user-code endpoint and maps camelCase and snake_case bodies", async () => {
    mockedPost.mockResolvedValueOnce({
      data: {
        userCode: "AB12CD",
        expiresAt: 1700000000000,
        clientName: "Health",
      },
    });
    await expect(fetchUserCode("rc-1", "abc")).resolves.toEqual({
      userCode: "AB12CD",
      expiresAt: 1700000000000,
      completed: false,
      clientName: "Health",
    });
    expect(mockedPost).toHaveBeenCalledWith("/openid4vp/response-code", {
      response_code: "rc-1",
      state: "abc",
    });

    mockedPost.mockResolvedValueOnce({
      data: { user_code: " 123456 ", expires_at: "1700000000000" },
    });
    await expect(fetchUserCode("rc-2", "abc")).resolves.toEqual({
      userCode: "123456",
      expiresAt: 1700000000000,
      completed: false,
      clientName: undefined,
    });
  });

  it("treats a body without a code as an invalid link", async () => {
    mockedPost.mockResolvedValueOnce({ data: {} });
    await expect(fetchUserCode("rc-3", "abc")).rejects.toBeInstanceOf(
      InvalidResponseCodeError,
    );
  });

  it("maps 4xx/410 responses to InvalidResponseCodeError and passes other errors through", async () => {
    mockedPost.mockRejectedValueOnce({ response: { status: 410 } });
    await expect(fetchUserCode("rc-4", "abc")).rejects.toMatchObject({
      name: "InvalidResponseCodeError",
      status: 410,
    });

    mockedPost.mockRejectedValueOnce(new HttpError("nope", 404));
    await expect(fetchUserCode("rc-5", "abc")).rejects.toBeInstanceOf(
      InvalidResponseCodeError,
    );

    mockedPost.mockRejectedValueOnce({ response: { status: 500 } });
    await expect(fetchUserCode("rc-6", "abc")).rejects.not.toBeInstanceOf(
      InvalidResponseCodeError,
    );

    mockedPost.mockRejectedValueOnce(new Error("network down"));
    await expect(fetchUserCode("rc-7", "abc")).rejects.toThrow("network down");
  });
});
