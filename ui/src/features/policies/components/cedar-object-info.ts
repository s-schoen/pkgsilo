import { cedarInfo, code } from "@/features/policies/components/cedar-info.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarObject } from "@/features/policies/utils/cedar-objects.ts";

// What the editor shows about an object that a policy names: its type, its names and its id. A name
// that the signed-in identity may not read is missing.
export function cedarObjectInfo(type: string, { id, name, username }: CedarObject): HTMLElement {
  return cedarInfo(
    [],
    [
      { label: m.cedarObjectType(), value: [code(type)] },
      ...(name === undefined ? [] : [{ label: m.cedarObjectName(), value: [name] }]),
      ...(username === undefined ? [] : [{ label: m.username(), value: [username] }]),
      { label: m.cedarObjectId(), value: [code(id)] },
    ],
  );
}
