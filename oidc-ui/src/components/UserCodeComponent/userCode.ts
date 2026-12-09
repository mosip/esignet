/** Supported code lengths (mosip/esignet#2563: 6–8 characters; 4 for short codes). */
export const USER_CODE_LENGTHS = [4, 6, 8] as const;
export type UserCodeLength = (typeof USER_CODE_LENGTHS)[number];
export const DEFAULT_USER_CODE_LENGTH: UserCodeLength = 6;

export type UserCodeMode = "numeric" | "alphanumeric";
export const DEFAULT_USER_CODE_MODE: UserCodeMode = "alphanumeric";

/** Coerces any configured length to one of {@link USER_CODE_LENGTHS}; invalid values become 6. */
export function normalizeUserCodeLength(raw: unknown): UserCodeLength {
  const n = typeof raw === "number" ? raw : Number(raw);
  return (USER_CODE_LENGTHS as readonly number[]).includes(n)
    ? (n as UserCodeLength)
    : DEFAULT_USER_CODE_LENGTH;
}

/** Coerces any configured mode; anything but "numeric" is alphanumeric. */
export function normalizeUserCodeMode(raw: unknown): UserCodeMode {
  return typeof raw === "string" && raw.trim().toLowerCase() === "numeric"
    ? "numeric"
    : DEFAULT_USER_CODE_MODE;
}

/** Upper-cases and strips every character the mode does not allow, then trims to `length`. */
export function sanitizeUserCode(
  raw: string,
  mode: UserCodeMode,
  length: number,
): string {
  const disallowed = mode === "numeric" ? /[^0-9]/g : /[^0-9A-Z]/g;
  return raw.toUpperCase().replace(disallowed, "").slice(0, length);
}
