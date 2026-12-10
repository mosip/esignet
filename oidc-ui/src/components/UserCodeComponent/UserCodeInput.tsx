import {
  Fragment,
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type ClipboardEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import useCountdown from "../../hooks/useCountdown";
import { EXPIRY_WARNING_SEC, formatCountdown } from "../../utils/expiry";
import { AlertIcon, ClockIcon } from "../common/Icons";
import {
  DEFAULT_USER_CODE_MODE,
  normalizeUserCodeLength,
  sanitizeUserCode,
  type UserCodeMode,
} from "./userCode";

export interface UserCodeInputProps {
  /** Base id for the boxes (`<id>-0`, `<id>-1`, …). */
  id?: string;
  /** Number of boxes: 4, 6 or 8. Default 6. */
  length?: number;
  /**
   * Controlled value. When given, the component renders exactly this value
   * (sanitised) and reports edits through `onChange`; leave it undefined for an
   * uncontrolled field (use `defaultValue` to prefill one).
   */
  value?: string;
  /** Initial value of an uncontrolled field. */
  defaultValue?: string;
  onChange?: (value: string) => void;
  /** Fired when every box is filled. */
  onComplete?: (value: string) => void;
  /** Draw a divider in the middle of the boxes. Default true. */
  showDivider?: boolean;
  /** Accept digits only, or digits and letters. Default alphanumeric. */
  mode?: UserCodeMode;
  /** Not editable; renders exactly like an editable field (no fading). Default false. */
  disabled?: boolean;
  autoFocus?: boolean;
  /** Epoch milliseconds the code expires at; null/undefined for no expiry. */
  expiresAtMs?: number | null;
  /** Show the countdown under the boxes. Default true. */
  showExpiry?: boolean;
  /** Fired once when the countdown reaches zero. */
  onExpire?: () => void;
  /** The countdown turns into an amber pill under this many seconds. Default 30. */
  expiryWarningSec?: number;
  /** Text before the mm:ss countdown ("Code expires in"). */
  expiresInLabel?: string;
  /** Text shown once the code expired. */
  expiredLabel?: string;
  /** Text shown when a typed character is dropped ("Use letters and numbers only."). */
  invalidCharLabel?: string;
  /** Error shown under the boxes (wrong code, …); also marks the boxes red. */
  error?: string;
  /** Extra line under the countdown, rendered as a pill ("1 attempt left"). */
  hint?: ReactNode;
  ariaLabel?: string;
  className?: string;
}

const DEFAULT_EXPIRES_IN = "Code expires in";
const DEFAULT_EXPIRED = "This code has expired.";
const DEFAULT_INVALID_CHAR: Record<UserCodeMode, string> = {
  alphanumeric: "Use letters and numbers only.",
  numeric: "Use numbers only.",
};

/**
 * Segmented one-time-code field (eSignet UXD "user code", Desktop 13–18).
 *
 * The value is a plain string without gaps: box *i* shows character *i*.
 * Typing fills the focused box and moves on, Backspace on an empty box steps
 * back, pasting or autofill spreads the text over the boxes, and characters
 * the mode disallows are dropped with a short "letters and numbers only"
 * message. Usable both inside the flow (see `UserCodeComponent`) and on its
 * own (see `UserCodePage`).
 */
export default function UserCodeInput({
  id = "user-code",
  length: rawLength,
  value,
  defaultValue,
  onChange,
  onComplete,
  showDivider = true,
  mode = DEFAULT_USER_CODE_MODE,
  disabled = false,
  autoFocus = false,
  expiresAtMs = null,
  showExpiry = true,
  onExpire,
  expiryWarningSec = EXPIRY_WARNING_SEC,
  expiresInLabel = DEFAULT_EXPIRES_IN,
  expiredLabel = DEFAULT_EXPIRED,
  invalidCharLabel,
  error,
  hint,
  ariaLabel = "Login code",
  className,
}: UserCodeInputProps) {
  const length = normalizeUserCodeLength(rawLength);
  const [internal, setInternal] = useState<string>(() =>
    sanitizeUserCode(defaultValue ?? "", mode, length),
  );
  const [charError, setCharError] = useState(false);
  const code =
    value !== undefined ? sanitizeUserCode(value, mode, length) : internal;

  const boxesRef = useRef<Array<HTMLInputElement | null>>([]);
  const focusBox = (index: number) => {
    const target = Math.max(0, Math.min(length - 1, index));
    boxesRef.current[target]?.focus();
  };

  const commit = (next: string, focusIndex: number) => {
    if (disabled) return;
    setCharError(false);
    if (value === undefined) setInternal(next);
    if (next !== code) {
      onChange?.(next);
      if (next.length === length) onComplete?.(next);
    }
    focusBox(focusIndex);
  };

  /** Reports a dropped character (Desktop 15) without changing the value. */
  const reject = () => {
    if (!disabled) setCharError(true);
  };

  const insertAt = (index: number, text: string) => {
    const typed = sanitizeUserCode(text, mode, length);
    if (!typed) {
      reject();
      return;
    }
    const next = sanitizeUserCode(
      code.slice(0, index) + typed + code.slice(index + typed.length),
      mode,
      length,
    );
    commit(next, next.length >= length ? length - 1 : next.length);
    // Separators are tolerated silently; anything else that was dropped is reported.
    const cleaned = text.replace(/[\s-]/g, "");
    if (
      sanitizeUserCode(cleaned, mode, cleaned.length).length < cleaned.length
    ) {
      setCharError(true);
    }
  };

  const handleChange = (
    index: number,
    event: ChangeEvent<HTMLInputElement>,
  ) => {
    const raw = event.target.value;
    if (raw === "") {
      // The character in this box was deleted.
      commit(code.slice(0, index) + code.slice(index + 1), index);
      return;
    }
    if (raw.length > 1) {
      // Autofill or a paste that bypassed onPaste: spread it over the boxes.
      insertAt(index, raw);
      return;
    }
    const ch = sanitizeUserCode(raw, mode, 1);
    if (!ch) {
      reject();
      return;
    }
    const chars = code.split("");
    if (index < chars.length) {
      chars[index] = ch;
    } else {
      chars.push(ch);
    }
    commit(chars.join("").slice(0, length), index + 1);
  };

  const handleKeyDown = (
    index: number,
    event: KeyboardEvent<HTMLInputElement>,
  ) => {
    if (disabled) return;
    switch (event.key) {
      case "Backspace":
        if (!code[index] && index > 0) {
          event.preventDefault();
          commit(code.slice(0, index - 1) + code.slice(index), index - 1);
        }
        break;
      case "ArrowLeft":
        event.preventDefault();
        focusBox(index - 1);
        break;
      case "ArrowRight":
        event.preventDefault();
        focusBox(index + 1);
        break;
      default:
        break;
    }
  };

  const handlePaste = (
    index: number,
    event: ClipboardEvent<HTMLInputElement>,
  ) => {
    if (disabled) return;
    event.preventDefault();
    insertAt(index, event.clipboardData.getData("text"));
  };

  const remaining = useCountdown(expiresAtMs, true);
  const expired = remaining === 0;
  const expiringSoon =
    remaining !== null && !expired && remaining < expiryWarningSec;
  const expireFiredRef = useRef(false);
  useEffect(() => {
    if (!expired) {
      expireFiredRef.current = false;
      return;
    }
    if (expireFiredRef.current) return;
    expireFiredRef.current = true;
    onExpire?.();
  }, [expired, onExpire]);

  const dividerAt = showDivider ? length / 2 : -1;
  const shownError =
    error ??
    (charError ? (invalidCharLabel ?? DEFAULT_INVALID_CHAR[mode]) : undefined);
  const describedBy = shownError ? `${id}-error` : undefined;

  return (
    <div
      className={`user-code${disabled ? " user-code--readonly" : ""}${className ? ` ${className}` : ""}`}
      data-testid="user-code"
      data-length={length}
      data-mode={mode}
    >
      <div
        className="user-code__boxes"
        role="group"
        aria-label={ariaLabel}
        aria-describedby={describedBy}
      >
        {Array.from({ length }, (_, index) => (
          <Fragment key={index}>
            {index === dividerAt && (
              <span
                className="user-code__divider"
                aria-hidden="true"
                data-testid="user-code-divider"
              />
            )}
            <input
              ref={(el) => {
                boxesRef.current[index] = el;
              }}
              id={`${id}-${index}`}
              className={`user-code__box${error ? " user-code__box--error" : ""}`}
              data-testid={`user-code-box-${index}`}
              type="text"
              value={code[index] ?? ""}
              inputMode={mode === "numeric" ? "numeric" : "text"}
              pattern={mode === "numeric" ? "[0-9]*" : "[0-9A-Za-z]*"}
              autoCapitalize="characters"
              autoCorrect="off"
              spellCheck={false}
              autoComplete={index === 0 ? "one-time-code" : "off"}
              autoFocus={autoFocus && !disabled && index === 0}
              readOnly={disabled}
              aria-disabled={disabled || undefined}
              tabIndex={disabled ? -1 : 0}
              aria-label={`${ariaLabel} ${index + 1}`}
              aria-invalid={error ? true : undefined}
              onChange={(e) => handleChange(index, e)}
              onKeyDown={(e) => handleKeyDown(index, e)}
              onPaste={(e) => handlePaste(index, e)}
              onFocus={(e) => e.currentTarget.select()}
            />
          </Fragment>
        ))}
      </div>
      {shownError && (
        <p
          id={`${id}-error`}
          className="user-code__error"
          role="alert"
          data-testid="user-code-error"
        >
          <AlertIcon />
          <span>{shownError}</span>
        </p>
      )}
      {showExpiry && remaining !== null && (
        <p
          className={`user-code__expiry${
            expired
              ? " user-code__expiry--expired"
              : expiringSoon
                ? " user-code__expiry--warning"
                : ""
          }`}
          data-testid="user-code-expiry"
          data-expiring={expiringSoon ? "true" : undefined}
          role="status"
        >
          {expired ? (
            <>
              <AlertIcon />
              <span>{expiredLabel}</span>
            </>
          ) : (
            <>
              <ClockIcon />
              <span>{expiresInLabel}</span>{" "}
              <strong>{formatCountdown(remaining)}</strong>
            </>
          )}
        </p>
      )}
      {hint && (
        <p className="user-code__pill" data-testid="user-code-hint">
          {hint}
        </p>
      )}
    </div>
  );
}
