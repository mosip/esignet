interface StorageOptions {
  bindingKey: string | null;
  expiresAt: number | null;
}

const BINDING_STORAGE_KEY = "binding_key";

export function setBindingKey({ bindingKey, expiresAt }: StorageOptions) {
  if (!bindingKey) {
    return;
  }
  const payload = { bindingKey, expiresAt };
  try {
    localStorage.setItem(BINDING_STORAGE_KEY, JSON.stringify(payload));
  } catch {
    // Continue without same-device binding persistence.
  }
}

export function getBindingKey(): string {
  try {
    const rawData = localStorage.getItem(BINDING_STORAGE_KEY);
    localStorage.removeItem(BINDING_STORAGE_KEY);

    if (!rawData) {
      return "";
    }

    const parsed: unknown = JSON.parse(rawData);
    if (!parsed || typeof parsed !== "object") {
      return "";
    }

    const { bindingKey, expiresAt } = parsed as Partial<StorageOptions>;
    if (
      expiresAt !== null &&
      (typeof expiresAt !== "number" || !Number.isFinite(expiresAt))
    ) {
      return "";
    }
    if (typeof expiresAt === "number" && Date.now() > expiresAt) {
      return "";
    }

    return typeof bindingKey === "string" ? bindingKey : "";
  } catch {
    return "";
  }
}
