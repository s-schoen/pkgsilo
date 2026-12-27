import { codeEditorData } from "@/components/ui/code-editor";

import type { CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

// The objects that a policy can name, as the extensions of Cedar read them from the editor's state.
export const cedarObjectsData = codeEditorData<CedarObjects>(new Map());
