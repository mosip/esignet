import { ApiService, HttpError } from "./api.service";
import { USER_CODE_API } from "../constants/routes";
import { getBindingKey } from "../hooks/useStorage";

/** Query parameter (or URL-fragment parameter) carrying the wallet's response code. */
export const RESPONSE_CODE_PARAM = "response_code";

export interface UserCodeResponse {
  /** completed, a boolean which show whether user-code reuired or not */
  completed: boolean;
  /** The one-time code the user types on the desktop login page. */
  userCode: string;
  /** Epoch milliseconds the code expires at, when the server reports it. */
  expiresAt?: number;
  /** Name of the relying party the login is for, when the server reports it. */
  clientName?: string;
}

/** HTTP statuses that mean the link is invalid, expired or already used. */
const INVALID_LINK_STATUSES = new Set([400, 401, 403, 404, 409, 410]);

export class InvalidResponseCodeError extends Error {
  readonly status?: number;
  constructor(status?: number) {
    super("response code is invalid, expired or already used");
    this.name = "InvalidResponseCodeError";
    this.status = status;
  }
}

/**
 * Reads the response code the wallet put on the page URL: a query parameter,
 * or a parameter in the fragment (mosip/esignet#2563 sends it in the fragment
 * so it never reaches server logs).
 */
export function readResponseCode(href: string = window.location.href): string {
  try {
    const url = new URL(href);
    const fromQuery = url.searchParams.get(RESPONSE_CODE_PARAM);
    if (fromQuery) return fromQuery.trim();
    const fragment = url.hash.startsWith("#") ? url.hash.slice(1) : url.hash;
    const fromHash = new URLSearchParams(fragment).get(RESPONSE_CODE_PARAM);
    return fromHash?.trim() ?? "";
  } catch {
    return "";
  }
}

/**
 * Read state query param
 * @returns string
 */
export function readState(href: string = window.location.href): string {
  try {
    const url = new URL(href);
    const fromQuery = url.searchParams.get("state");
    if (fromQuery) return fromQuery.trim();
    return "";
  } catch {
    return "";
  }
}

/**
 * Exchanges the wallet's response code for the user code. Rejects with
 * {@link InvalidResponseCodeError} when the server says the link is invalid,
 * expired or already used, and with the transport error otherwise.
 */
export async function fetchUserCode(
  responseCode: string,
  state: string,
): Promise<UserCodeResponse> {
  if (!responseCode) throw new InvalidResponseCodeError();
  try {
    const hasBindingData = (data: string | null | undefined): boolean =>
      data !== undefined && data !== null && data !== "";
    const binding = getBindingKey();
    const { data } = await ApiService.post<Record<string, unknown>>(
      USER_CODE_API,
      {
        [RESPONSE_CODE_PARAM]: responseCode,
        state,
        ...(hasBindingData(binding) && { binding }),
      },
    );
    const completed = pickBoolean(data, "completed");
    if (completed) {
      return {
        completed,
        userCode: "",
      };
    }
    const userCode = pickString(data, "userCode", "user_code");
    if (!userCode) throw new InvalidResponseCodeError();
    const expiresAt = pickNumber(data, "expiresAt", "expires_at");
    return {
      completed,
      userCode,
      expiresAt: expiresAt ?? undefined,
      clientName: pickString(data, "clientName", "client_name") || undefined,
    };
  } catch (error) {
    if (error instanceof InvalidResponseCodeError) throw error;
    const status =
      error instanceof HttpError
        ? error.code
        : (error as { response?: { status?: number } })?.response?.status;
    if (status !== undefined && INVALID_LINK_STATUSES.has(status)) {
      throw new InvalidResponseCodeError(status);
    }
    throw error instanceof Error ? error : new Error(String(error));
  }
}

function pickString(data: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const v = data?.[key];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}

function pickBoolean(
  data: Record<string, unknown>,
  ...keys: string[]
): boolean {
  for (const key of keys) {
    const v = data?.[key];
    if (typeof v === "boolean") return !!v;
  }
  return false;
}

function pickNumber(
  data: Record<string, unknown>,
  ...keys: string[]
): number | null {
  for (const key of keys) {
    const v = data?.[key];
    const n = typeof v === "number" ? v : Number(v);
    if (v !== undefined && v !== null && v !== "" && Number.isFinite(n))
      return n;
  }
  return null;
}
