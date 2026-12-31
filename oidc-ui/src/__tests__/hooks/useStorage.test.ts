import { describe, it, expect, vi, afterEach } from "vitest";
import { getBindingKey, setBindingKey } from "../../hooks/useStorage";

function createMemoryStorage() {
  const store = new Map<string, string>();
  return {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => {
      store.set(k, v);
    },
    removeItem: (k: string) => {
      store.delete(k);
    },
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("useStorage binding key helpers", () => {
  it("stores, reads once, and removes a valid binding key", () => {
    const storage = createMemoryStorage();
    vi.stubGlobal("localStorage", storage);

    setBindingKey({ bindingKey: "bk-123", expiresAt: Date.now() + 60_000 });
    expect(getBindingKey()).toBe("bk-123");
    expect(getBindingKey()).toBe("");
  });

  it("returns empty string for expired binding keys", () => {
    const storage = createMemoryStorage();
    vi.stubGlobal("localStorage", storage);

    setBindingKey({ bindingKey: "bk-old", expiresAt: Date.now() - 1_000 });
    expect(getBindingKey()).toBe("");
  });

  it("returns empty string when stored JSON is corrupt or non-object", () => {
    const storage = createMemoryStorage();
    vi.stubGlobal("localStorage", storage);

    storage.setItem("binding_key", "{bad json");
    expect(getBindingKey()).toBe("");

    storage.setItem("binding_key", "null");
    expect(getBindingKey()).toBe("");

    storage.setItem("binding_key", JSON.stringify({ bindingKey: 42 }));
    expect(getBindingKey()).toBe("");

    storage.setItem(
      "binding_key",
      JSON.stringify({ bindingKey: "example-key", expiresAt: "1" }),
    );
    expect(getBindingKey()).toBe("");

    storage.setItem(
      "binding_key",
      JSON.stringify({ bindingKey: "bk-null-exp", expiresAt: null }),
    );
    expect(getBindingKey()).toBe("bk-null-exp");
  });

  it("returns empty string when localStorage is unavailable or throws", () => {
    vi.stubGlobal("localStorage", undefined);
    expect(getBindingKey()).toBe("");
    expect(() =>
      setBindingKey({ bindingKey: "bk-1", expiresAt: null }),
    ).not.toThrow();

    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
      removeItem: () => {
        throw new Error("blocked");
      },
    });
    expect(getBindingKey()).toBe("");
    expect(() =>
      setBindingKey({ bindingKey: "bk-1", expiresAt: null }),
    ).not.toThrow();
  });
});
