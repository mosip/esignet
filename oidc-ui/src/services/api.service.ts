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
