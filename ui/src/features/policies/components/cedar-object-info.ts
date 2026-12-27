import { cedarInfo, code } from "@/features/policies/components/cedar-info.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarObject } from "@/features/policies/utils/cedar-objects.ts";
import type { CedarEntity } from "@/features/policies/utils/cedar-tree.ts";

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

// What the editor shows about an entity that the list of its type lacks. It can't tell why.
export function cedarUnknownObjectInfo({ type, id }: CedarEntity): HTMLElement {
  return cedarInfo(
    [m.cedarObjectUnknownInfo()],
    [
      { label: m.cedarObjectType(), value: [code(type)] },
      { label: m.cedarObjectId(), value: [code(id)] },
    ],
  );
}
