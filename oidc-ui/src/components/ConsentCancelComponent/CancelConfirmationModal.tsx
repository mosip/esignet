import { useEffect, useId, useRef, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";

interface CancelConfirmationModalProps {
  header: string;
  message: string;
  stayLabel: string;
  discontinueLabel: string;
  onStay: () => void;
  onDiscontinue: () => void;
}

export default function CancelConfirmationModal({
  header,
  message,
  stayLabel,
  discontinueLabel,
  onStay,
  onDiscontinue,
}: CancelConfirmationModalProps) {
  const titleId = useId();
  const messageId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);
  const stayRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    stayRef.current?.focus();
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previousOverflow;
    };
  }, []);

  // Escape behaves like Stay; Tab cycles within the dialog.
  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      onStay();
      return;
    }
    if (event.key !== "Tab" || !dialogRef.current) return;

    const focusable = Array.from(
      dialogRef.current.querySelectorAll<HTMLElement>("button:not([disabled])"),
    );
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  return createPortal(
    <div className="consent-cancel-modal" data-testid="consent-cancel-modal">
      <div className="consent-cancel-modal__backdrop" aria-hidden="true" />
      <div className="consent-cancel-modal__container">
        <div
          ref={dialogRef}
          role="dialog"
          aria-modal="true"
          aria-labelledby={titleId}
          aria-describedby={messageId}
          className="consent-cancel-modal__dialog"
          onKeyDown={handleKeyDown}
        >
          <div className="consent-cancel-modal__icon" aria-hidden="true">
            <span>!</span>
          </div>
          <h2 id={titleId} className="consent-cancel-modal__title">
            {header}
          </h2>
          <p id={messageId} className="consent-cancel-modal__message">
            {message}
          </p>
          <div className="consent-cancel-modal__actions">
            <button
              ref={stayRef}
              id="consent-cancel-stay"
              type="button"
              className="consent-cancel-modal__stay"
              onClick={onStay}
            >
              {stayLabel}
            </button>
            <button
              id="consent-cancel-discontinue"
              type="button"
              className="consent-cancel-modal__discontinue"
              onClick={onDiscontinue}
            >
              {discontinueLabel}
            </button>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}
