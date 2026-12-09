interface StorageOptions {
  bindingKey: string | null;

  expiresAt: number | null;
}

function useSetStorage({ bindingKey, expiresAt }: StorageOptions) {
  if (bindingKey) {
    const key = `binding_key`;
    const payload = { bindingKey, expiresAt };
    localStorage.setItem(key, JSON.stringify(payload));
  }
}

function useGetStorage(): string {
  const key = `binding_key`;
  const rawData = localStorage.getItem(key);

  localStorage.removeItem(key);

  if (!rawData) return "";

  const parsed: StorageOptions = JSON.parse(rawData);

  if (parsed.expiresAt && Date.now() > parsed.expiresAt) {
    return "";
  }

  return parsed.bindingKey as string;
}

export { useGetStorage, useSetStorage };
