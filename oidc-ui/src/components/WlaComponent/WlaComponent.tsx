import { useCallback, useMemo, type KeyboardEvent } from "react";
import { useTranslation, type ComponentRenderContext } from "@thunderid/react";
import QrCodeComponent from "../QrCodeComponent/QrCodeComponent";
import UserCodeComponent from "../UserCodeComponent/UserCodeComponent";
import { resolveUserCodeConfig } from "../UserCodeComponent/UserCodeModel";
import { sanitizeUserCode } from "../UserCodeComponent/userCode";
import useCountdown from "../../hooks/useCountdown";
import useOnlineStatus from "../../hooks/useOnlineStatus";
import {
  DEFAULT_SUBMIT_LABEL,
  resolveSubmitAction,
  resolveUserCodeIdentifier,
  resolveWlaPhase,
  toQrCodeComponent,
  toUserCodeComponent,
  type WlaFlowComponent,
} from "./WlaModel";

interface WlaProps {
  component: WlaFlowComponent;
  context: ComponentRenderContext;
}

/**
 * Wallet login (OpenID4VP) in a single flow step: the `QR_CODE` screens first,
 * the `USER_CODE` screens once the wallet has answered (eSignet UXD Desktop
 * 05–18). It composes the two existing components rather than replacing them.
 *
 * - `qr` phase: {@link QrCodeComponent} creates the request on mount, renders
 *   the QR and polls by submitting the step's poll action, exactly as the
 *   stand-alone `QR_CODE` component does.
 * - `user_code` phase: entered when the executor publishes
 *   `openid4vpUserCodeRequired=true`. {@link UserCodeComponent} keeps the
 *   typed code in the SDK form under `userCodeIdentifier`; the Verify button
 *   rendered here (the step has no submit button of its own, it would show
 *   under the QR too) submits `submitAction` with that code once every box is
 *   filled. Enter in a box submits as well. The button goes away with the
 *   "code has expired" screen, whose Start again button is the component's.
 */
export default function WlaComponent({ component, context }: WlaProps) {
  const { t } = useTranslation();
  const additionalData = context.additionalData;
  const online = useOnlineStatus();

  const phase = useMemo(
    () => resolveWlaPhase(component, additionalData ?? {}),
    [component, additionalData],
  );
  const qrComponent = useMemo(() => toQrCodeComponent(component), [component]);
  const userCodeComponent = useMemo(
    () => toUserCodeComponent(component),
    [component],
  );
  const identifier = resolveUserCodeIdentifier(component);
  const submitAction = resolveSubmitAction(component);

  const config = useMemo(
    () => resolveUserCodeConfig(userCodeComponent, additionalData ?? {}),
    [userCodeComponent, additionalData],
  );
  const rawValue = context.formValues?.[identifier] ?? config.prefill;
  const code = sanitizeUserCode(rawValue ?? "", config.mode, config.length);

  // Same countdown UserCodeInput runs, so the Verify button disappears together
  // with the boxes when the code expires (Desktop 18).
  const remaining = useCountdown(
    phase === "user_code" ? config.expiresAtMs : null,
    phase === "user_code",
  );
  const expired = phase === "user_code" && remaining === 0;

  const onSubmit = context.onSubmit;
  const isLoading = context.isLoading;
  const complete = code.length === config.length;
  const canSubmit =
    phase === "user_code" &&
    Boolean(onSubmit) &&
    complete &&
    !expired &&
    !isLoading &&
    online;

  const submit = useCallback(() => {
    if (!onSubmit) return;
    // The SDK uses the component id as the flow action and only sends the
    // inputs given here, so the code travels under the flow input identifier.
    onSubmit({ ...component, id: submitAction }, { [identifier]: code }, true);
  }, [onSubmit, component, submitAction, identifier, code]);

  // Enter in a code box: submit the code, never the SDK form (there is no
  // submit button in this step for it to pick).
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (phase !== "user_code" || event.key !== "Enter") return;
    if (
      !(event.target instanceof HTMLInputElement) ||
      !event.target.classList.contains("user-code__box")
    )
      return;
    event.preventDefault();
    if (canSubmit) submit();
  };

  return (
    <div
      className={`wla wla--${phase} flex flex-col items-center gap-4 w-full`}
      data-testid="wla-component"
      data-phase={phase}
      onKeyDown={onKeyDown}
    >
      {phase === "qr" ? (
        <QrCodeComponent key="qr" component={qrComponent} context={context} />
      ) : (
        <>
          <UserCodeComponent
            key="user_code"
            component={userCodeComponent}
            context={context}
          />
          {onSubmit && !expired && (
            <button
              type="button"
              className="qr-code-button wla__submit"
              onClick={submit}
              disabled={!canSubmit}
              data-testid="wla-submit-button"
            >
              {t(component.submitLabel ?? DEFAULT_SUBMIT_LABEL)}
            </button>
          )}
        </>
      )}
    </div>
  );
}
