import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";
import WlaComponent from "./WlaComponent";
import type { WlaFlowComponent } from "./WlaModel";

/** Renderer registered for the `WLA` component type in main.tsx. */
export default function WlaRenderer(
  component: EmbeddedFlowComponent,
  context: ComponentRenderContext,
) {
  return (
    <div className="wla-renderer w-full">
      <WlaComponent
        key={component.id}
        component={component as WlaFlowComponent}
        context={context}
      />
    </div>
  );
}
