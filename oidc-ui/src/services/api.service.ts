import axios from "axios";
import { SOMETHING_WENT_WRONG } from "../constants/routes";
import type { NavigateFunction } from "react-router-dom";

const API_BASE_URL = import.meta.env.DEV
  ? (import.meta.env.VITE_API_URL ?? "")
  : window.origin + (import.meta.env.VITE_API_URL ?? "");

export class HttpError extends Error {
  code: number;
  constructor(message: string, code: number) {
    super(message);
    this.code = code;
  }
}

/** Axios instance. */
export const ApiService = axios.create({
  withCredentials: true,
  baseURL: API_BASE_URL,
});

/**
 * Sets up the response interceptor to navigate to error pages on HTTP errors.
 * Call once at app init with the router's navigate function.
 */
export function setupResponseInterceptor(navigate: NavigateFunction): void {
  ApiService.interceptors.response.use(
    (response) => response,
    (error) => {
      const status = (error as { response?: { status?: number } })?.response
        ?.status;
      if (status && status >= 400) {
        navigate(SOMETHING_WENT_WRONG, { state: { code: status } });
      }
      return Promise.reject(
        error instanceof Error ? error : new Error(String(error)),
      );
    },
  );
}
