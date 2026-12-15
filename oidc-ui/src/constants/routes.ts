// Authorization endpoints
export const CSRF = "/csrf/token";
// Exchanges the wallet's response_code for the one-time user code (mosip/esignet#2563).
export const USER_CODE_API = "/openid4vp/response-code";

// Route endpoints
export const SOMETHING_WENT_WRONG = "/something-went-wrong";
export const PAGE_NOT_FOUND = "/page-not-found";
export const LOGIN = "/signin";
export const ESIGNET_DETAIL = "/";
export const NETWORK_ERROR = "/network-error";
export const OAUTH_ERROR = "/error";
// "Code Page": shows the user code on the phone after a wallet presentation; outside the flow.
export const USER_CODE = "/user-code";
