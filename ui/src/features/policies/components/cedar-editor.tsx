import { CodeEditor } from "@/components/ui/code-editor";
import { useCedarEditor } from "@/features/policies/hooks/use-cedar-editor.ts";

import type { ComponentProps } from "react";

type CedarEditorProps = Omit<ComponentProps<typeof CodeEditor>, "extensions" | "data">;

// The CodeEditor for a policy's source, which highlights and completes Cedar, and shows the names of
// the objects after their IDs.
export function CedarEditor(props: CedarEditorProps) {
  const cedar = useCedarEditor(props.isReadOnly ? props.value : undefined);
  return <CodeEditor {...props} {...cedar} />;
}
