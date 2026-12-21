import { useEffect, useRef, useState } from "react";
import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";
import { Button, useTranslation } from "@thunderid/react";
import CancelConfirmationModal from "./CancelConfirmationModal";
import { buildDenySubmission, CONSENT_CANCEL_TEXT } from "./ConsentCancelModel";

/**
 * Consent screen Cancel button. Opens a confirmation dialog; only Discontinue
 * submits the original deny action, exactly as the SDK's button would.
 */
export default function ConsentCancelComponent({
  component,
  context,
}: {
  component: EmbeddedFlowComponent;
  context: ComponentRenderContext;
}) {
  const { t } = useTranslation();
  const [isConfirmOpen, setIsConfirmOpen] = useState(false);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const restoreFocusRef = useRef(false);

  const text = (entry: { key: string; fallback: string }) => {
    const value = t(entry.key);
    return value && value !== entry.key ? value : entry.fallback;
  };

  useEffect(() => {
    if (!isConfirmOpen && restoreFocusRef.current) {
      restoreFocusRef.current = false;
      cancelRef.current?.focus();
    }
  }, [isConfirmOpen]);

  const handleStay = () => {
    restoreFocusRef.current = true;
    setIsConfirmOpen(false);
  };

  const handleDiscontinue = () => {
    setIsConfirmOpen(false);
    if (!context.onSubmit) return;
    const { data, skipValidation, resetFirst } = buildDenySubmission(
      component,
      context,
    );
    if (resetFirst) context.resetForm?.();
    context.onSubmit(component, data, skipValidation);
  };

  const isPrimary = component.variant?.toLowerCase() === "primary";
  const disabled = context.isLoading || Boolean(component.config?.disabled);

  return (
    <>
      <Button
        ref={cancelRef}
        id={component.id}
        type="button"
        fullWidth
        variant={isPrimary ? "solid" : "outline"}
        color={isPrimary ? "primary" : "secondary"}
        className={["thunderid-signin__button", component.classes]
          .filter(Boolean)
          .join(" ")}
        disabled={disabled}
        aria-haspopup="dialog"
        aria-expanded={isConfirmOpen}
        onClick={() => setIsConfirmOpen(true)}
      >
        {text(CONSENT_CANCEL_TEXT.cancel)}
      </Button>
      {isConfirmOpen && (
        <CancelConfirmationModal
          header={text(CONSENT_CANCEL_TEXT.header)}
          message={text(CONSENT_CANCEL_TEXT.message)}
          stayLabel={text(CONSENT_CANCEL_TEXT.stay)}
          discontinueLabel={text(CONSENT_CANCEL_TEXT.discontinue)}
          onStay={handleStay}
          onDiscontinue={handleDiscontinue}
        />
      )}
    </>
  );
}
