import type {
  ComponentRenderContext,
  EmbeddedFlowComponent,
} from "@thunderid/react";
import UserCodeComponent from "./UserCodeComponent";
import type { UserCodeFlowComponent } from "./UserCodeModel";

/** Renderer registered for the `USER_CODE` component type in main.tsx. */
export default function UserCodeRenderer(
  component: EmbeddedFlowComponent,
  context: ComponentRenderContext,
) {
  return (
    <div className="user-code-renderer w-full">
      <UserCodeComponent
        key={component.id}
        component={component as UserCodeFlowComponent}
        context={context}
      />
    </div>
  );
}
