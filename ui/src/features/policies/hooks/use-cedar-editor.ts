import { useMemo } from "react";

import { cedarExtensions } from "@/features/policies/components/cedar-extensions.ts";
import {
  cedarDistributionsData,
  cedarObjectsData,
} from "@/features/policies/components/cedar-objects-data.ts";
import { useCedarDistributions } from "@/features/policies/hooks/use-cedar-distributions.ts";
import { useCedarObjects } from "@/features/policies/hooks/use-cedar-objects.ts";
import { namedEntityTypes } from "@/features/policies/utils/cedar-objects.ts";

// The props that make a CodeEditor one for Cedar, with the names of the objects: <CodeEditor {...cedar} />.
// Given the source of a read-only editor, only the lists of the types that it names load. Without one,
// all do, since the user may write any of them.
export function useCedarEditor(readOnlySource?: string) {
  const types = useMemo(
    () => (readOnlySource === undefined ? "all" : namedEntityTypes(readOnlySource)),
    [readOnlySource],
  );
  const objects = useCedarObjects(types);
  const loadDistributions = useCedarDistributions();
  const data = useMemo(
    () => [cedarObjectsData.of(objects), cedarDistributionsData.of(loadDistributions)],
    [objects, loadDistributions],
  );

  return { extensions: cedarExtensions, data };
}
