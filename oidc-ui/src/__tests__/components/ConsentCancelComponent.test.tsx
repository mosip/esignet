import { describe, it, expect, vi, beforeEach } from "vitest";
import { forwardRef, type ButtonHTMLAttributes } from "react";
import { render, screen, fireEvent } from "@testing-library/react";
import ConsentCancelComponent from "../../components/ConsentCancelComponent/ConsentCancelComponent";
import ConsentCancelRenderer from "../../components/ConsentCancelComponent/ConsentCancelRenderer";
import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";

const translations: Record<string, string> = {};
const mockT = vi.fn((key: string) => translations[key] ?? key);

vi.mock("@thunderid/react", () => ({
  useTranslation: () => ({ t: mockT }),
  Button: forwardRef<
    HTMLButtonElement,
    ButtonHTMLAttributes<HTMLButtonElement> & Record<string, unknown>
  >((props, ref) => {
    const domProps = { ...props };
    delete domProps.fullWidth;
    delete domProps.variant;
    delete domProps.color;
    return <button ref={ref} {...domProps} />;
  }),
}));

function makeComponent(
  overrides: Partial<EmbeddedFlowComponent> = {},
): EmbeddedFlowComponent {
  return {
    id: "action_deny",
    type: "ACTION",
    eventType: "TRIGGER",
    label: "{{t(consent:deny)}}",
    ...overrides,
  } as EmbeddedFlowComponent;
}

function makeContext(
  overrides: Partial<ComponentRenderContext> = {},
): ComponentRenderContext {
  return {
    onSubmit: vi.fn(),
    resetForm: vi.fn(),
    onInputChange: vi.fn(),
    formValues: { optional_claim: "true" },
    formErrors: {},
    touchedFields: {},
    isLoading: false,
    isFormValid: true,
    authType: "signin",
    ...overrides,
  } as ComponentRenderContext;
}

const openDialog = () =>
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

describe("ConsentCancelComponent", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    for (const key of Object.keys(translations)) delete translations[key];
  });

  it("opens the confirmation dialog on Cancel without submitting or resetting", () => {
    const context = makeContext();
    render(<ConsentCancelComponent component={makeComponent()} context={context} />);

    expect(screen.queryByRole("dialog")).toBeNull();
    openDialog();

    const dialog = screen.getByRole("dialog", { name: "Please confirm" });
    expect(dialog).toHaveAttribute("aria-modal", "true");
    expect(dialog).toHaveAccessibleDescription("Do you wish to continue?");
    expect(screen.getByRole("button", { name: "Stay" })).toHaveFocus();
    expect(context.onSubmit).not.toHaveBeenCalled();
    expect(context.resetForm).not.toHaveBeenCalled();
  });

  it("uses locale translations when the bundle provides them", () => {
    Object.assign(translations, {
      "consent.deny": "Annuler",
      "consent.cancel_confirm_header": "Veuillez confirmer",
      "consent.cancel_stay": "Rester",
    });
    render(<ConsentCancelComponent component={makeComponent()} context={makeContext()} />);

    fireEvent.click(screen.getByRole("button", { name: "Annuler" }));
    expect(screen.getByRole("dialog", { name: "Veuillez confirmer" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Rester" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Discontinue" })).toBeDefined();
  });

  it("Stay closes the dialog, keeps the form untouched and returns focus to Cancel", () => {
    const context = makeContext();
    render(<ConsentCancelComponent component={makeComponent()} context={context} />);

    openDialog();
    fireEvent.click(screen.getByRole("button", { name: "Stay" }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
    expect(context.onSubmit).not.toHaveBeenCalled();
    expect(context.resetForm).not.toHaveBeenCalled();
  });

  it("Escape behaves like Stay and backdrop clicks do not submit", () => {
    const context = makeContext();
    render(<ConsentCancelComponent component={makeComponent()} context={context} />);

    openDialog();
    fireEvent.click(document.querySelector(".consent-cancel-modal__backdrop")!);
    expect(screen.getByRole("dialog")).toBeDefined();

    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(context.onSubmit).not.toHaveBeenCalled();
  });

  it("keeps Tab focus inside the dialog", () => {
    render(<ConsentCancelComponent component={makeComponent()} context={makeContext()} />);
    openDialog();

    const dialog = screen.getByRole("dialog");
    const stay = screen.getByRole("button", { name: "Stay" });
    const discontinue = screen.getByRole("button", { name: "Discontinue" });

    discontinue.focus();
    fireEvent.keyDown(dialog, { key: "Tab" });
    expect(stay).toHaveFocus();

    fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
    expect(discontinue).toHaveFocus();
  });

  it("Discontinue submits the deny action exactly like the SDK's reset/trigger button", () => {
    const component = makeComponent();
    const context = makeContext();
    render(<ConsentCancelComponent component={component} context={context} />);

    openDialog();
    fireEvent.click(screen.getByRole("button", { name: "Discontinue" }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(context.resetForm).toHaveBeenCalledTimes(1);
    expect(context.onSubmit).toHaveBeenCalledWith(component, {}, true);
    const resetOrder = vi.mocked(context.resetForm!).mock.invocationCallOrder[0];
    const submitOrder = vi.mocked(context.onSubmit!).mock.invocationCallOrder[0];
    expect(resetOrder).toBeLessThan(submitOrder);
  });

  it("Discontinue on a SUBMIT action sends the SDK's denied consent decisions", () => {
    const component = makeComponent({ eventType: "SUBMIT" });
    const context = makeContext({
      additionalData: {
        consentPrompt: {
          purposes: [
            {
              purposeName: "openid",
              essential: [{ name: "name" }],
              optional: [{ name: "email" }],
            },
          ],
        },
      },
    });
    render(<ConsentCancelComponent component={component} context={context} />);

    openDialog();
    fireEvent.click(screen.getByRole("button", { name: "Discontinue" }));

    expect(context.resetForm).not.toHaveBeenCalled();
    const [submitted, data, skipValidation] = vi.mocked(context.onSubmit!).mock.calls[0];
    expect(submitted).toBe(component);
    expect(skipValidation).toBe(false);
    expect(data).toMatchObject({ optional_claim: "true" });
    expect(JSON.parse(data!.consent_decisions)).toEqual({
      approved: false,
      reason: "user_denied",
      purposes: [
        {
          approved: false,
          purposeName: "openid",
          elements: [
            { approved: false, name: "name" },
            { approved: false, name: "email" },
          ],
        },
      ],
    });
  });

  it("disables Cancel while the flow is loading", () => {
    render(
      <ConsentCancelComponent
        component={makeComponent()}
        context={makeContext({ isLoading: true })}
      />,
    );
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
  });
});

describe("ConsentCancelRenderer", () => {
  it("renders the Cancel button for the deny action", () => {
    render(<>{ConsentCancelRenderer(makeComponent(), makeContext())}</>);
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveAttribute(
      "id",
      "action_deny",
    );
  });
});
