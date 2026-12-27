import { codeEditorData } from "@/components/ui/code-editor";

import type { CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

// The objects that a policy can name, as the extensions of Cedar read them from the editor's state.
export const cedarObjectsData = codeEditorData<CedarObjects>(new Map());

// Gives the names of a repository's distributions, or undefined if nothing can be said: there's no such
// repository, the signed-in identity may not read them, or they failed to load. It loads them when
// it's called first, so call it only for a repository that the text names.
export type LoadCedarDistributions = (
  repositoryId: string,
) => Promise<ReadonlyArray<string> | undefined>;

export const cedarDistributionsData = codeEditorData<LoadCedarDistributions>(() =>
  Promise.resolve(undefined),
);
