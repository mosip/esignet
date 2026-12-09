import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { BackButtonComponent, BackButtonRenderer } from "../../components";
import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";

const mockT = vi.fn((key: string) => key);
const mockResolveFlowTemplateLiterals = vi.fn(
  (label: string) => `resolved:${label}`,
);

vi.mock("@thunderid/react", () => ({
  useTranslation: () => ({ t: mockT }),
  resolveFlowTemplateLiterals: (label: string) =>
    mockResolveFlowTemplateLiterals(label),
}));

function makeComponent(
  overrides: Partial<EmbeddedFlowComponent> = {},
): EmbeddedFlowComponent {
  return {
    id: "back-btn",
    type: "BACK_BUTTON",
    label: undefined,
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
    formValues: {},
    formErrors: {},
    touchedFields: {},
    ...overrides,
  } as unknown as ComponentRenderContext;
}

describe("BackButtonComponent", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders the back button element", () => {
    render(
      <BackButtonComponent
        component={makeComponent()}
        context={makeContext()}
      />,
    );
    expect(screen.getByRole("button", { name: /app\.back/i })).toBeDefined();
  });

  it('falls back to t("app.back") when component has no label', () => {
    render(
      <BackButtonComponent
        component={makeComponent()}
        context={makeContext()}
      />,
    );
    expect(mockT).toHaveBeenCalledWith("app.back");
  });

  it("uses resolveFlowTemplateLiterals when component has a label", () => {
    const component = makeComponent({ label: "Go Back" });
    render(
      <BackButtonComponent component={component} context={makeContext()} />,
    );
    expect(mockResolveFlowTemplateLiterals).toHaveBeenCalledWith("Go Back");
    expect(screen.getByText("resolved:Go Back")).toBeDefined();
  });

  it("calls context.onSubmit with the component when clicked", () => {
    const context = makeContext();
    render(
      <BackButtonComponent component={makeComponent()} context={context} />,
    );
    fireEvent.click(screen.getByRole("button"));
    expect(context.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ id: "back-btn" }),
      {},
      true,
    );
  });

  it("calls context.resetForm before onSubmit", () => {
    const context = makeContext();
    render(
      <BackButtonComponent component={makeComponent()} context={context} />,
    );
    fireEvent.click(screen.getByRole("button"));
    const resetOrder = (context.resetForm as ReturnType<typeof vi.fn>).mock
      .invocationCallOrder[0];
    const submitOrder = (context.onSubmit as ReturnType<typeof vi.fn>).mock
      .invocationCallOrder[0];
    expect(resetOrder).toBeLessThan(submitOrder);
  });

  it("renders the left-arrow SVG icon", () => {
    render(
      <BackButtonComponent
        component={makeComponent()}
        context={makeContext()}
      />,
    );
    expect(screen.getByLabelText("left_arrow_icon")).toBeDefined();
  });

  it("does not throw when clicked and context.onSubmit is undefined (false branch)", () => {
    // Covers the `if (context.onSubmit)` false path in BackButtonComponent.
    const context = makeContext({
      onSubmit: undefined as unknown as ComponentRenderContext["onSubmit"],
    });
    render(
      <BackButtonComponent component={makeComponent()} context={context} />,
    );
    expect(() => fireEvent.click(screen.getByRole("button"))).not.toThrow();
  });
});

describe("BackButtonRenderer", () => {
  it("wraps BackButtonComponent in a back-button-renderer div", () => {
    const { container } = render(
      <>{BackButtonRenderer(makeComponent(), makeContext())}</>,
    );
    expect(container.querySelector(".back-button-renderer")).not.toBeNull();
  });

  it("passes component and context through to BackButtonComponent", () => {
    const context = makeContext();
    const { container } = render(
      <>{BackButtonRenderer(makeComponent(), context)}</>,
    );
    expect(container.querySelector("#back-button")).not.toBeNull();
  });
});

describe("BackButtonComponent — label parameters and alignment", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  const paramComponent = (overrides: Record<string, unknown> = {}) =>
    makeComponent({
      label: "Login with {{param(walletName)}}",
      labelParams: {
        walletName: {
          source: "openid4vpWalletName",
          default: "{{t(wallet:default_name)}}",
        },
      },
      ...overrides,
    } as Partial<EmbeddedFlowComponent>);

  it("fills label parameters from additionalData", () => {
    render(
      <BackButtonComponent
        component={paramComponent()}
        context={makeContext({
          additionalData: { openid4vpWalletName: "Inji Wallet" },
        } as Partial<ComponentRenderContext>)}
      />,
    );
    expect(screen.getByTestId("back-button-label")).toHaveTextContent(
      "resolved:Login with Inji Wallet",
    );
  });

  it("uses the parameter's default while additionalData has no value", () => {
    render(
      <BackButtonComponent
        component={paramComponent()}
        context={makeContext({ additionalData: {} } as Partial<ComponentRenderContext>)}
      />,
    );
    expect(mockResolveFlowTemplateLiterals).toHaveBeenCalledWith(
      "{{t(wallet:default_name)}}",
    );
    expect(screen.getByTestId("back-button-label")).toHaveTextContent(
      "resolved:Login with resolved:{{t(wallet:default_name)}}",
    );
  });

  it("accepts a plain additionalData key and leaves unknown params empty", () => {
    render(
      <BackButtonComponent
        component={paramComponent({
          label: "{walletName} / {{ param( other ) }}",
          labelParams: { walletName: "openid4vpWalletName", other: "missing" },
        })}
        context={makeContext({
          additionalData: { openid4vpWalletName: "Inji" },
        } as Partial<ComponentRenderContext>)}
      />,
    );
    expect(screen.getByTestId("back-button-label")).toHaveTextContent(
      "resolved:Inji /",
    );
  });

  it("centres the label when align is center", () => {
    const { container } = render(
      <BackButtonComponent
        component={paramComponent({ align: "center" })}
        context={makeContext()}
      />,
    );
    expect(container.querySelector("[data-align=center]")).not.toBeNull();
    expect(screen.getByTestId("back-button-label")).toHaveClass("text-center");
  });

  it("keeps the default left layout otherwise", () => {
    const { container } = render(
      <BackButtonComponent component={makeComponent({ label: "x" })} context={makeContext()} />,
    );
    expect(container.querySelector("[data-align]")).toBeNull();
    expect(screen.getByTestId("back-button-label")).not.toHaveClass("text-center");
  });
});
