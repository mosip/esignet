import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";
import ConsentCancelComponent from "./ConsentCancelComponent";

export default function ConsentCancelRenderer(
  component: EmbeddedFlowComponent,
  context: ComponentRenderContext,
) {
  return (
    <ConsentCancelComponent
      key={component.id}
      component={component}
      context={context}
    />
  );
}
