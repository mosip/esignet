import type { QrCodeFlowComponent } from "../QrCodeComponent/QrCodeModel";
import {
  parseFlag,
  type UserCodeFlowComponent,
} from "../UserCodeComponent/UserCodeModel";

/** `additionalData` keys the WLA step reads on top of the QR_CODE and USER_CODE ones. */
export const WLA_DATA_KEYS = {
  /**
   * Set to `"true"` by the OpenID4VP executor once the presentation is verified
   * and the user code shown on the wallet device has to be typed here
   * (`DataOpenID4VPUserCodeRequired` in thunder's flow/common/constants.go).
   */
  userCodeRequired: "openid4vpUserCodeRequired",
} as const;

/** Form field (flow input identifier) the typed code is submitted under. */
export const DEFAULT_USER_CODE_IDENTIFIER = "user_code";
/** Flow action the Verify button submits when none is configured. */
export const DEFAULT_SUBMIT_ACTION = "submit_user_code";
/** i18n key of the Verify button label when none is configured. */
export const DEFAULT_SUBMIT_LABEL = "button.verify";

/**
 * Which half of the wallet login the component shows.
 *
 * qr        → the QR_CODE screens (Desktop 05–12): create the request, show
 *             the QR, poll until the wallet has answered
 * user_code → the USER_CODE screens (Desktop 13–18): the code read off the
 *             wallet device, with the Verify button
 */
export type WlaPhase = "qr" | "user_code";

/**
 * A `WLA` (wallet login) flow component: one step that combines `QR_CODE`
 * and `USER_CODE`. It accepts every option of both (see
 * {@link QrCodeFlowComponent} and {@link UserCodeFlowComponent}) plus the ones
 * below. The two originals both use `label`, so the WLA component takes the
 * phase-specific `qrLabel` / `userCodeLabel` instead and leaves `label` alone.
 *
 * Polling and request creation work exactly like `QR_CODE`: the component
 * submits `action.ref` (falling back to its own id) with no inputs. Once the
 * executor answers with `openid4vpUserCodeRequired=true` the user-code field
 * replaces the QR, and its Verify button submits `submitAction` with the code
 * under `userCodeIdentifier`.
 */
export interface WlaFlowComponent
  extends QrCodeFlowComponent,
    UserCodeFlowComponent {
  /** Subtitle above the QR (QR_CODE's `label`). Default `wallet.scan_title`. */
  qrLabel?: string;
  /** Title above the code boxes (USER_CODE's `label`). Default `user_code.title`. */
  userCodeLabel?: string;
  /** `additionalData` key that switches to the user-code phase. Default `openid4vpUserCodeRequired`. */
  userCodeRequiredSource?: string;
  /** Flow input identifier the code is submitted under. Default `user_code`. */
  userCodeIdentifier?: string;
  /** Flow action the Verify button submits. Default `submit_user_code`. */
  submitAction?: string;
  /** i18n key of the Verify button. Default `button.verify`. */
  submitLabel?: string;
}

const asString = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim() !== "" ? value.trim() : undefined;

/** Picks the phase from the executor's data: user code once it asked for one, QR otherwise. */
export function resolveWlaPhase(
  component: WlaFlowComponent,
  additionalData: Record<string, unknown> = {},
): WlaPhase {
  const key =
    asString(component.userCodeRequiredSource) ?? WLA_DATA_KEYS.userCodeRequired;
  return parseFlag(additionalData[key], false) ? "user_code" : "qr";
}

export function resolveUserCodeIdentifier(component: WlaFlowComponent): string {
  return asString(component.userCodeIdentifier) ?? DEFAULT_USER_CODE_IDENTIFIER;
}

export function resolveSubmitAction(component: WlaFlowComponent): string {
  return asString(component.submitAction) ?? DEFAULT_SUBMIT_ACTION;
}

/** Keeps only the properties that have a value, so defaults of the target component apply. */
function compact<T extends object>(value: T): T {
  return Object.fromEntries(
    Object.entries(value).filter(([, v]) => v !== undefined),
  ) as T;
}

/**
 * The `QR_CODE` component the QR phase renders: the WLA component's id and
 * action (so polling submits the same flow action) with the QR options.
 */
export function toQrCodeComponent(
  component: WlaFlowComponent,
): QrCodeFlowComponent {
  return compact({
    id: component.id,
    ref: component.ref,
    type: "QR_CODE",
    action: component.action,
    classes: component.classes,
    label: component.qrLabel,
    source: component.source,
    size: component.size,
    walletName: component.walletName,
    walletLogoUrl: component.walletLogoUrl,
    appDownloadUri: component.appDownloadUri,
    pollInterval: component.pollInterval,
    activePollInterval: component.activePollInterval,
  }) as QrCodeFlowComponent;
}

/**
 * The `USER_CODE` component the user-code phase renders. Its `ref` is the
 * flow input identifier, because that is the form field `UserCodeComponent`
 * keeps the typed value under and the Verify button submits.
 */
export function toUserCodeComponent(
  component: WlaFlowComponent,
): UserCodeFlowComponent {
  return compact({
    id: component.id,
    ref: resolveUserCodeIdentifier(component),
    type: "USER_CODE",
    classes: component.classes,
    label: component.userCodeLabel,
    length: component.length,
    showDivider: component.showDivider,
    inputMode: component.inputMode,
    disabled: component.disabled,
    value: component.value,
    showExpiry: component.showExpiry,
    expiresAtSource: component.expiresAtSource,
    expiresInSource: component.expiresInSource,
    validitySource: component.validitySource,
    restartAction: component.restartAction,
  }) as UserCodeFlowComponent;
}

