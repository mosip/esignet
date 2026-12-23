import { useContext } from "react";
import { I18nContext } from "@thunderid/react";

/**
 * English fallback translations used when ThunderIDProvider is not available.
 * This ensures components render readable text even outside the SDK context
 * (e.g., when accessing /esignet-details without applicationId query param).
 */
const FALLBACK_EN: Record<string, string> = {
  "app.footer.powered_by": "Powered by",
  "app.network_error.title": "No Internet Connection",
  "app.network_error.description": "Please check your network connection and try again.",
  "app.network_error.try_again": "Try Again",
  "app.otp.resend_timer": "You can resend the OTP in",
  "app.otp.timed_out": "Timed out",
  "app.otp.submit": "Submit",
  "app.back": "Back",
  "app.esignet_details": "eSignet Details",
  "user_code.input_label": "Login code",
  "code_page.title": "Your login code",
  "code_page.desc": "Use this code to finish logging in to {{param(clientName)}}.",
  "code_page.desc_generic": "Use this code to finish logging in.",
  "code_page.copy": "Copy code",
  "code_page.copied": "Copied",
  "code_page.how_title": "How to use it",
  "code_page.step_copy": "Copy the code.",
  "code_page.step_back": "Go back to the eSignet page where you started logging in.",
  "code_page.step_paste": "Paste or type the code, then click Verify.",
  "code_page.never_share": "Never share this code with anyone.",
  "code_page.loading": "Fetching your code…",
  "code_page.invalid_title": "This link is no longer valid",
  "code_page.invalid_desc": "The link is invalid, has expired or was already used. Start the login again from your wallet.",
  "code_page.error_title": "Something went wrong",
  "code_page.error_desc": "We couldn't fetch your code. Please try again from your wallet.",
  "code_page.complete_title": "VC Verification Completed",
  "code_page.complete_desc": "Please go back to the eSignet tab where you started the transaction to provide your consent and complete the transaction.",
  "code_page.close_countdown": "This tab will automatically close in {{param(seconds)}}",
  "code_page.close_fallback": "If this tab does not close automatically, close it and return to the eSignet tab.",
  "errors.heading": "Error",
  "errors.something_went_wrong": "Something went wrong",
  "errors.unexpected_error": "An unexpected error occurred. Please try again later.",
  "errors.page_not_found": "Page Not Found",
  "errors.network.unavailable": "Network unavailable. Please check your connection.",
  "errors.login_failed.title": "We couldn’t complete your login.",
  "errors.login_failed.description": "There was a problem with the login request. Please try again and if the problem continues, contact the site admin.",
  "messages.loading.placeholder": "Loading...",
};

/**
 * Safe translation hook that works both inside and outside ThunderIDProvider.
 *
 * When inside ThunderIDProvider (login flow), returns the SDK's `t()` function
 * which resolves translations from the i18n bundle served by the meta endpoint.
 *
 * When outside ThunderIDProvider (e.g., /esignet-details without applicationId),
 * returns a function that looks up English fallback strings.
 */
export function useAppTranslation() {
  const i18n = useContext(I18nContext);

  if (i18n) {
    return { t: i18n.t, isTranslationAvailable: true };
  }

  // Substitutes {{param(name)}} placeholders like the SDK's t() does.
  const fallbackT = (
    key: string,
    params?: Record<string, string | number>,
  ): string => {
    const text = FALLBACK_EN[key] ?? key;
    if (!params) return text;
    return text.replace(/\{\{param\((\w+)\)\}\}/g, (match, name: string) =>
      params[name] !== undefined ? String(params[name]) : match,
    );
  };

  return { t: fallbackT, isTranslationAvailable: false };
}
