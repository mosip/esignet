import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation, type ComponentRenderContext } from "@thunderid/react";
import UserCodeInput from "./UserCodeInput";
import { ClockBadge } from "../common/Icons";
import { resolveUserCodeConfig, type UserCodeFlowComponent } from "./UserCodeModel";
import { sanitizeUserCode } from "./userCode";

interface UserCodeComponentProps {
  component: UserCodeFlowComponent;
  context: ComponentRenderContext;
}

const I18N = {
  title: "user_code.title",
  desc: "user_code.desc",
  inputLabel: "user_code.input_label",
  expiresIn: "user_code.expires_in",
  expiredTitle: "user_code.expired_title",
  expiredDesc: "user_code.expired_desc",
  expiredDescMinuteOne: "user_code.expired_desc_minute_one",
  expiredDescMinutes: "user_code.expired_desc_minutes",
  expiredDescSeconds: "user_code.expired_desc_seconds",
  startAgain: "user_code.start_again",
  mismatch: "user_code.mismatch",
  attemptLeftOne: "user_code.attempt_left_one",
  attemptsLeftOther: "user_code.attempts_left_other",
  invalidChar: "user_code.invalid_char",
  invalidCharNumeric: "user_code.invalid_char_numeric",
} as const;

/**
 * Flow renderer for the `USER_CODE` component (eSignet UXD Desktop 13–18): the
 * segmented code field with its countdown (amber under 30 s) and the
 * attempts-left pill under it, the "code doesn't match" error the executor
 * reports through `additionalData`, and the "code has expired" screen with its
 * Start again button; its "a code works for … only" line is worded from the
 * code lifetime the executor publishes. The value is kept in the SDK form under
 * the component's `ref` (falling back to its id), so the step's regular submit
 * button sends it; a prefilled value is pushed into the form once on mount.
 * Once expired, the step's submit button is hidden by App.css
 * (`form:has(.user-code-field__expired)`), since the renderer cannot reach it.
 */
export default function UserCodeComponent({
  component,
  context,
}: UserCodeComponentProps) {
  const { t } = useTranslation();
  const fieldRef = component.ref ?? component.id;
  const additionalData = context.additionalData;
  const config = useMemo(
    () => resolveUserCodeConfig(component, additionalData ?? {}),
    [component, additionalData],
  );

  const formValue = context.formValues?.[fieldRef];
  const value = formValue ?? config.prefill;
  const onInputChange = context.onInputChange;
  const prefill = config.prefill;

  // Make a prefilled code part of the form, otherwise submit would not carry it.
  useEffect(() => {
    if (formValue === undefined && prefill) onInputChange(fieldRef, prefill);
  }, [formValue, prefill, fieldRef, onInputChange]);

  // After a wrong code the boxes start empty again (Desktop 17); the SDK may
  // still hold the rejected value, so clear it once.
  const resetForm = context.resetForm;
  const clearedRef = useRef(false);
  useEffect(() => {
    if (config.serverError && formValue && !clearedRef.current) {
      clearedRef.current = true;
      resetForm?.();
    }
  }, [config.serverError, formValue, resetForm]);

  const [expired, setExpired] = useState(false);
  const onSubmit = context.onSubmit;

  if (expired) {
    const validity = config.validitySecs;
    const expiredDesc =
      validity === null
        ? t(I18N.expiredDesc)
        : validity % 60 !== 0
          ? t(I18N.expiredDescSeconds, { count: validity })
          : validity === 60
            ? t(I18N.expiredDescMinuteOne)
            : t(I18N.expiredDescMinutes, { count: validity / 60 });
    return (
      <div
        className="user-code-field user-code-field__expired flex flex-col items-center gap-2 w-full"
        data-testid="user-code-expired"
        role="alert"
      >
        <ClockBadge />
        <p className="user-code-field__title">{t(I18N.expiredTitle)}</p>
        <p className="user-code-field__desc">{expiredDesc}</p>
        {onSubmit && (
          <button
            type="button"
            className="qr-code-button"
            data-testid="user-code-restart-button"
            onClick={() =>
              onSubmit({ ...component, id: config.restartAction }, {}, true)
            }
          >
            {t(I18N.startAgain)}
          </button>
        )}
      </div>
    );
  }

  const invalidCharLabel = t(
    config.mode === "numeric" ? I18N.invalidCharNumeric : I18N.invalidChar,
  );
  // A value that reached the form with characters the mode disallows (autofill,
  // a restored form, …) is reported like a dropped keystroke (Desktop 15).
  const invalidValue =
    typeof value === "string" &&
    sanitizeUserCode(value, config.mode, config.length) !==
      value.toUpperCase().slice(0, config.length);
  const formError = context.formErrors?.[fieldRef] || undefined;
  const error =
    formError ??
    (config.serverError
      ? t(I18N.mismatch)
      : invalidValue
        ? invalidCharLabel
        : undefined);
  const hint =
    config.attemptsLeft !== null
      ? config.attemptsLeft === 1
        ? t(I18N.attemptLeftOne)
        : t(I18N.attemptsLeftOther, { count: config.attemptsLeft })
      : undefined;

  return (
    <div
      className="user-code-field flex flex-col items-center gap-3 w-full"
      data-testid="user-code-component"
    >
      <p className="user-code-field__title text-center">
        {component.label ? t(component.label) : t(I18N.title)}
      </p>
      <p className="user-code-field__desc text-center">
        {t(I18N.desc, { length: config.length })}
      </p>
      <UserCodeInput
        id={fieldRef}
        length={config.length}
        value={value}
        onChange={(next) => onInputChange(fieldRef, next)}
        showDivider={config.showDivider}
        mode={config.mode}
        disabled={config.disabled}
        autoFocus={!config.disabled}
        expiresAtMs={config.expiresAtMs}
        showExpiry={config.showExpiry}
        onExpire={() => setExpired(true)}
        expiresInLabel={t(I18N.expiresIn)}
        expiredLabel={t(I18N.expiredTitle)}
        invalidCharLabel={invalidCharLabel}
        error={error}
        hint={hint}
        ariaLabel={t(I18N.inputLabel)}
      />
    </div>
  );
}
