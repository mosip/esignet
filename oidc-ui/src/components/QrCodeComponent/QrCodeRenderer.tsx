import type { ComponentRenderContext } from "@thunderid/react";
import QrCodeComponent from "./QrCodeComponent";
import type { QrCodeFlowComponent } from "./QrCodeModel";

export default function QrCodeRenderer(
  component: QrCodeFlowComponent,
  context: ComponentRenderContext,
) {
  return (
    <div className="qr-code-renderer w-full">
      <QrCodeComponent
        key={component.id}
        component={component}
        context={context}
      />
    </div>
  );
}
