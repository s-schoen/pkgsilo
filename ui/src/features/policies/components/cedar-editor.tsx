import { CodeEditor } from "@/components/ui/code-editor";
import { cedarExtensions } from "@/features/policies/components/cedar-extensions.ts";

import type { ComponentProps } from "react";

type CedarEditorProps = Omit<ComponentProps<typeof CodeEditor>, "extensions">;

// The CodeEditor for a policy's source, which highlights and completes Cedar.
export function CedarEditor(props: CedarEditorProps) {
  return <CodeEditor {...props} extensions={cedarExtensions} />;
}
