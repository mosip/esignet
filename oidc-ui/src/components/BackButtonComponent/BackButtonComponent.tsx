import type { ComponentRenderContext } from "@thunderid/react";
import { useTranslation, resolveFlowTemplateLiterals } from "@thunderid/react";
import {
  resolveLabelParams,
  substituteLabelParams,
  type BackButtonFlowComponent,
} from "./backButton";

export default function BackButtonComponent({
  component,
  context,
}: {
  component: BackButtonFlowComponent;
  context: ComponentRenderContext;
}) {
  const { t } = useTranslation();

  const resolveText = (text: string) => resolveFlowTemplateLiterals(text, { t });
  // `labelParams` fills `{{param(name)}}` in the label from additionalData, which lets a
  // step title read "Login with <wallet>" once the executor has reported the wallet name.
  const resolvedLabel = component.label
    ? substituteLabelParams(
        resolveText(component.label),
        resolveLabelParams(component.labelParams, context.additionalData, resolveText),
      )
    : t("app.back");
  const centered = component.align === "center";

  const handleBackButtonClick = () => {
    if (context.onSubmit) {
      context.resetForm?.();
      context.onSubmit(component, {}, true);
    }
  };

  return (
    <>
      <div
        className={`flex items-center${centered ? " relative justify-center" : ""}`}
        data-align={centered ? "center" : undefined}
      >
        <div className={`inline w-max mb-1${centered ? " absolute start-0" : ""}`}>
          <button
            id="back-button"
            type="button"
            aria-label={resolvedLabel}
            onClick={() => handleBackButtonClick()}
            className="back-button-color cursor-pointer text-2xl font-semibold justify-start rtl:rotate-180 relative top-[2px]"
          >
            <svg
              width="15"
              height="13"
              viewBox="0 0 15 13"
              fill="none"
              xmlns="http://www.w3.org/2000/svg"
              className="me-2 relative top-[2px]"
              aria-label="left_arrow_icon"
            >
              <g clipPath="url(#clip0_171_703)">
                <path
                  d="M5.96463 12.0845L5.78413 11.8961L0.512572 6.39538L0.346802 6.2224L0.512572 6.04942L5.78413 0.548692L5.96463 0.360352L6.14513 0.548692L7.09357 1.53836L7.25934 1.71134L7.09357 1.88432L3.83751 5.28193H14.155H14.405V5.53193V6.91287V7.16287H14.155H3.83751L7.09357 10.5605L7.25934 10.7335L7.09357 10.9064L6.14513 11.8961L5.96463 12.0845Z"
                  fill="currentColor"
                />
                <path
                  d="M5.96458 11.7231L6.91302 10.7335L3.2516 6.91286H14.1549V5.53192H3.2516L6.91302 1.71133L5.96458 0.721663L0.693018 6.22239L5.96458 11.7231ZM5.96458 12.4458L0.000488281 6.22239L5.96458 -0.000976562L7.60555 1.71133L4.4233 5.03192H14.6549V7.41286H4.4233L7.60555 10.7335L5.96458 12.4458Z"
                  fill="currentColor"
                />
              </g>
              <defs>
                <clipPath id="clip0_171_703">
                  <rect width="14.654" height="12.447" fill="white" />
                </clipPath>
              </defs>
            </svg>
          </button>
        </div>
        <div
          className={`inline mx-2 font-semibold my-3${centered ? " text-center px-6" : ""}`}
          data-testid="back-button-label"
        >
          {resolvedLabel}
        </div>
      </div>
    </>
  );
}
