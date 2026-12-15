import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";

/** Flow action id of the consent screen's deny action (flow-esignet.yaml). */
export const CONSENT_DENY_ACTION_ID = "action_deny";

/** Translation keys with English fallbacks used until a locale bundle provides them. */
export const CONSENT_CANCEL_TEXT = {
  cancel: { key: "consent.deny", fallback: "Cancel" },
  header: { key: "consent.cancel_confirm_header", fallback: "Please confirm" },
  message: {
    key: "consent.cancel_confirm_message",
    fallback: "Do you wish to continue?",
  },
  stay: { key: "consent.cancel_stay", fallback: "Stay" },
  discontinue: { key: "consent.cancel_discontinue", fallback: "Discontinue" },
} as const;

// Mirrors ConsentConstants.REASON_USER_DENIED, which @thunderid/react does not re-export.
const REASON_USER_DENIED = "user_denied";

interface ConsentPromptElement {
  name: string;
}

interface ConsentPromptPurpose {
  purposeName: string;
  essential?: ConsentPromptElement[];
  optional?: ConsentPromptElement[];
}

interface ConsentPrompt {
  purposes?: ConsentPromptPurpose[];
}

export interface DenySubmission {
  data: Record<string, string>;
  skipValidation: boolean;
  resetFirst: boolean;
}

/**
 * Builds the submission the SDK's default action button would send for this
 * component, so Discontinue keeps the exact behaviour the Deny button had.
 */
export function buildDenySubmission(
  component: EmbeddedFlowComponent,
  context: Pick<ComponentRenderContext, "formValues" | "additionalData">,
): DenySubmission {
  const isSubmitEvent = (component.eventType ?? "").toUpperCase() === "SUBMIT";

  if (!isSubmitEvent) {
    return { data: {}, skipValidation: true, resetFirst: true };
  }

  const data: Record<string, string> = { ...context.formValues };
  const consentPrompt = context.additionalData?.consentPrompt as
    | ConsentPrompt
    | undefined;

  if (consentPrompt) {
    data.consent_decisions = JSON.stringify({
      approved: false,
      reason: REASON_USER_DENIED,
      purposes: (consentPrompt.purposes ?? []).map((purpose) => ({
        approved: false,
        elements: [...(purpose.essential ?? []), ...(purpose.optional ?? [])].map(
          (element) => ({ approved: false, name: element.name }),
        ),
        purposeName: purpose.purposeName,
      })),
    });
  }

  return { data, skipValidation: false, resetFirst: false };
}
