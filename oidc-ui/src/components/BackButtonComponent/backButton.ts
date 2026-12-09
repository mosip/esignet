import type { EmbeddedFlowComponent } from "@thunderid/react";

/** A label parameter: an `additionalData` key, or a key with a fallback template. */
export type BackButtonLabelParam =
  | string
  | { source?: string; default?: string };

/** A `BACK_BUTTON` flow component with the esignet page-title extensions. */
export interface BackButtonFlowComponent extends EmbeddedFlowComponent {
  /** `center` centres the label in the row; the arrow stays at the start. */
  align?: string;
  /**
   * Parameters substituted into the label (`{{param(name)}}` or `{name}`),
   * read from `additionalData` by key, e.g. `{ walletName: "openid4vpWalletName" }`
   * or `{ walletName: { source: "openid4vpWalletName", default: "{{t(wallet:default_name)}}" } }`.
   */
  labelParams?: Record<string, BackButtonLabelParam>;
}

const asText = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim() !== "" ? value : undefined;

/** Resolves each label parameter from `additionalData`, falling back to its default. */
export function resolveLabelParams(
  params: BackButtonFlowComponent["labelParams"],
  additionalData: Record<string, unknown> | undefined,
  resolveText: (text: string) => string,
): Record<string, string> {
  const out: Record<string, string> = {};
  if (!params) return out;
  for (const [name, spec] of Object.entries(params)) {
    const source = typeof spec === "string" ? spec : spec?.source;
    const fallback = typeof spec === "string" ? undefined : spec?.default;
    const value = source ? asText(additionalData?.[source]) : undefined;
    out[name] = value ?? (fallback ? resolveText(fallback) : "");
  }
  return out;
}

const escapeRegExp = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** Substitutes `{{param(name)}}` and `{name}` placeholders, like the SDK's `t()` does. */
export function substituteLabelParams(
  text: string,
  params: Record<string, string>,
): string {
  return Object.entries(params).reduce((acc, [name, value]) => {
    const key = escapeRegExp(name);
    return acc
      .replace(
        new RegExp(`\\{\\{\\s*param\\(\\s*${key}\\s*\\)\\s*\\}\\}`, "g"),
        () => value,
      )
      .replace(new RegExp(`\\{${key}\\}`, "g"), () => value);
  }, text);
}
