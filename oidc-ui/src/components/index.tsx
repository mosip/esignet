import SbiCustomRenderer from "./SbiComponent/SbiCustomRenderer";
import ResendOtpRenderer from "./ResendOtpComponent/ResendOtpRenderer";
import BackButtonRenderer from "./BackButtonComponent/BackButtonRenderer";
import CaptchaRenderer from "./CaptchaComponent/CaptchaRenderer";
import SelectComponentRenderer from "./SelectComponent/SelectComponentRenderer";
import QrCodeRenderer from "./QrCodeComponent/QrCodeRenderer";
import UserCodeRenderer from "./UserCodeComponent/UserCodeRenderer";
import WlaRenderer from "./WlaComponent/WlaRenderer";
import ConsentCancelRenderer from "./ConsentCancelComponent/ConsentCancelRenderer";

import SbiComponent from "./SbiComponent/SbiComponent";
import ResendOtpComponent from "./ResendOtpComponent/ResendOtpComponent";
import BackButtonComponent from "./BackButtonComponent/BackButtonComponent";
import CaptchaComponent from "./CaptchaComponent/CaptchaComponent";
import SelectComponent from "./SelectComponent/SelectComponent";
import QrCodeComponent from "./QrCodeComponent/QrCodeComponent";
import UserCodeComponent from "./UserCodeComponent/UserCodeComponent";
import UserCodeInput from "./UserCodeComponent/UserCodeInput";
import WlaComponent from "./WlaComponent/WlaComponent";
import ConsentCancelComponent from "./ConsentCancelComponent/ConsentCancelComponent";

import GoogleReCaptcha from "./CaptchaComponent/GoogleReCaptcha";
import HCaptcha from "./CaptchaComponent/HCaptcha";
import CloudflareTurnstile from "./CaptchaComponent/CloudflareTurnstile";

export {
  // export all renderers
  SbiCustomRenderer,
  ResendOtpRenderer,
  BackButtonRenderer,
  CaptchaRenderer,
  SelectComponentRenderer,
  QrCodeRenderer,
  UserCodeRenderer,
  WlaRenderer,
  ConsentCancelRenderer,

  // export all components
  SbiComponent,
  ResendOtpComponent,
  BackButtonComponent,
  CaptchaComponent,
  SelectComponent,
  QrCodeComponent,
  UserCodeComponent,
  // standalone segmented code field (no SDK dependency)
  UserCodeInput,
  // QR_CODE + USER_CODE in one step
  WlaComponent,
  // consent Cancel button with confirmation dialog
  ConsentCancelComponent,

  // export all captcha providers
  GoogleReCaptcha,
  HCaptcha,
  CloudflareTurnstile,
};

// export type from captcha model
export type {
  CaptchaFlowComponent,
  CaptchaProvider,
  CaptchaComponentProps,
  CaptchaProps,
  CaptchaComponentType,
} from "./CaptchaComponent/CaptchaModel";

// export type from resend otp model
export type { ResendOtpFlowComponent } from "./ResendOtpComponent/ResendOtpModel";

// export types and constants from qr code model
export type {
  QrCodeFlowComponent,
  QrCodeViewData,
} from "./QrCodeComponent/QrCodeModel";
export { OpenId4VpStatus, QR_DATA_KEYS } from "./QrCodeComponent/QrCodeModel";

// export types and constants from the user code model / input
export type {
  UserCodeFlowComponent,
  UserCodeConfig,
} from "./UserCodeComponent/UserCodeModel";
export { USER_CODE_DATA_KEYS } from "./UserCodeComponent/UserCodeModel";
export type { UserCodeInputProps } from "./UserCodeComponent/UserCodeInput";
export type {
  UserCodeLength,
  UserCodeMode,
} from "./UserCodeComponent/userCode";
// Length/mode helpers (USER_CODE_LENGTHS, sanitizeUserCode, …) live in
// ./UserCodeComponent/userCode and are imported from there directly.

// export types and constants from the wallet login (WLA) model
export type { WlaFlowComponent, WlaPhase } from "./WlaComponent/WlaModel";
export {
  WLA_DATA_KEYS,
  DEFAULT_USER_CODE_IDENTIFIER,
  DEFAULT_SUBMIT_ACTION,
} from "./WlaComponent/WlaModel";

// export constants from the consent cancel model
export { CONSENT_DENY_ACTION_ID } from "./ConsentCancelComponent/ConsentCancelModel";
