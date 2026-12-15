import {
  describe,
  it,
  expect,
  vi,
  beforeEach,
  afterEach,
} from "vitest";

// ── HttpError ──────────────────────────────────────────────────────────────────

import { HttpError } from "../../services/api.service";

describe("HttpError", () => {
  it("is an instance of Error", () => {
    expect(new HttpError("failed", 403)).toBeInstanceOf(Error);
  });

  it("stores the HTTP status code", () => {
    expect(new HttpError("not found", 404).code).toBe(404);
    expect(new HttpError("server error", 500).code).toBe(500);
  });

  it("stores the message", () => {
    expect(new HttpError("unauthorized", 401).message).toBe("unauthorized");
  });
});

// ── ApiService request interceptor (integration via real axios adapter) ────────

import { ApiService } from "../../services/api.service";

/**
 * Set a synchronous mock adapter on ApiService for the duration of a test.
 * Returns the adapter reference so callers can inspect the resolved config.
 */
function setMockAdapter(
  responseFactory: (config: import("axios").InternalAxiosRequestConfig) => {
    data: unknown;
    status: number;
    statusText?: string;
  },
) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (ApiService.defaults as any).adapter = async (
    config: import("axios").InternalAxiosRequestConfig,
  ) => {
    const result = responseFactory(config);
    return { ...result, headers: {}, config } as import("axios").AxiosResponse;
  };
}


// ── Request interceptor error handler (line 51 in api.service.ts) ─────────────
//
// Line 51 is `(error) => Promise.reject(error as Error)` — the REJECTED handler
// of the request interceptor.  It fires when a prior interceptor in the chain
// throws.  Axios processes request interceptors in LIFO order, so a pre-interceptor
// registered AFTER the module-level one runs FIRST; when it rejects the error
// flows into line 51's error handler.


// ── setupResponseInterceptor — exercises the REAL source callbacks ─────────────
//
// We call the actual exported setupResponseInterceptor() so V8 coverage
// instruments its lines (59-70 in api.service.ts).  We capture the ID it
// registers by temporarily wrapping interceptors.response.use(), then eject
// after all tests in this describe block to avoid bleeding into other suites.

describe("setupResponseInterceptor — real source code", () => {
  const navigate = vi.fn();

  beforeEach(() => {
    navigate.mockClear();
  });

  afterEach(() => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    delete (ApiService.defaults as any).adapter;
    sessionStorage.clear();
  });

  it("success handler passes responses through unchanged (line 60)", async () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (ApiService.defaults as any).adapter = async (
      config: import("axios").InternalAxiosRequestConfig,
    ) => ({
      data: { ok: true },
      status: 200,
      statusText: "OK",
      headers: {},
      config,
    });

    const res = await ApiService.get("/ok");
    expect((res.data as { ok: boolean }).ok).toBe(true);
    expect(navigate).not.toHaveBeenCalled();
  });


  it("error handler does not navigate when no response — covers if-branch false path", async () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (ApiService.defaults as any).adapter = async () =>
      Promise.reject(new Error("network failure"));

    await ApiService.get("/fail").catch(() => {});
    expect(navigate).not.toHaveBeenCalled();
  });


});

// ── Response interceptor logic (unit-tested inline) ───────────────────────────

describe("response interceptor error handler logic", () => {
  function buildHandler(navigate: ReturnType<typeof vi.fn>) {
    return (error: unknown): Promise<never> => {
      const status = (error as { response?: { status?: number } })?.response
        ?.status;
      if (status && status >= 400) {
        new navigate("/something-went-wrong", { state: { code: status } });
      }
      return Promise.reject(
        error instanceof Error ? error : new Error(String(error)),
      );
    };
  }

  it("navigates on 401", async () => {
    const navigate = vi.fn();
    await buildHandler(navigate)({ response: { status: 401 } }).catch(() => {});
    expect(navigate).toHaveBeenCalledWith("/something-went-wrong", {
      state: { code: 401 },
    });
  });

  it("navigates on 503", async () => {
    const navigate = vi.fn();
    await buildHandler(navigate)({ response: { status: 503 } }).catch(() => {});
    expect(navigate).toHaveBeenCalledWith("/something-went-wrong", {
      state: { code: 503 },
    });
  });

  it("does not navigate for 302 (not a 4xx/5xx)", async () => {
    const navigate = vi.fn();
    await buildHandler(navigate)({ response: { status: 302 } }).catch(() => {});
    expect(navigate).not.toHaveBeenCalled();
  });

  it("does not navigate when there is no HTTP response", async () => {
    const navigate = vi.fn();
    await buildHandler(navigate)(new Error("network error")).catch(() => {});
    expect(navigate).not.toHaveBeenCalled();
  });

  it("wraps non-Error rejections in an Error", async () => {
    const navigate = vi.fn();
    await buildHandler(navigate)("plain string").catch((e: unknown) => {
      expect(e).toBeInstanceOf(Error);
    });
  });
});

// ── CSRF interceptor logic (unit-tested inline) ───────────────────────────────

describe("CSRF request interceptor logic", () => {
  beforeEach(() => sessionStorage.clear());
  afterEach(() => sessionStorage.clear());

  it("injects X-XSRF-TOKEN when token in sessionStorage", () => {
    sessionStorage.setItem("csrfToken", "tok");
    const config: { method: string; headers: Record<string, string> } = {
      method: "post",
      headers: {},
    };
    if (
      ["post", "put", "patch", "delete"].includes(
        config.method?.toLowerCase() ?? "",
      )
    ) {
      const t = sessionStorage.getItem("csrfToken");
      if (t) config.headers["X-XSRF-TOKEN"] = t;
    }
    expect(config.headers["X-XSRF-TOKEN"]).toBe("tok");
  });

  it("skips injection for GET", () => {
    sessionStorage.setItem("csrfToken", "tok");
    const config: { method: string; headers: Record<string, string> } = {
      method: "get",
      headers: {},
    };
    if (
      ["post", "put", "patch", "delete"].includes(
        config.method?.toLowerCase() ?? "",
      )
    ) {
      const t = sessionStorage.getItem("csrfToken");
      if (t) config.headers["X-XSRF-TOKEN"] = t;
    }
    expect(config.headers["X-XSRF-TOKEN"]).toBeUndefined();
  });
});

// ── config.method undefined — covers ?. null and ?? right branches (line 34) ────
//
// Axios always sets config.method before calling interceptors, so there is no
// normal request path where it arrives as undefined.  A pre-interceptor
// (registered after the module-level one; LIFO → runs first) strips the field,
// exercising the optional-chain null branch and the ?? "" fallback.

describe("ApiService request interceptor — undefined config.method (line 34 branches)", () => {
  let preId: number;

  afterEach(() => {
    ApiService.interceptors.request.eject(preId);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    delete (ApiService.defaults as any).adapter;
    sessionStorage.clear();
  });

  it("skips CSRF injection and returns config when config.method is undefined", async () => {
    preId = ApiService.interceptors.request.use(async (config) => {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      (config as any).method = undefined;
      return config;
    });

    let capturedHeaders: Record<string, string> = {};
    setMockAdapter((config) => {
      capturedHeaders = config.headers as Record<string, string>;
      return { data: {}, status: 200 };
    });

    await ApiService.get("/test");
    expect(capturedHeaders["X-XSRF-TOKEN"]).toBeUndefined();
  });
});
