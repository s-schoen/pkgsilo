import { syntaxTree } from "@codemirror/language";

import { cedarActionInfo } from "@/features/policies/components/cedar-action-info.ts";
import {
  cedarObjectInfo,
  cedarUnknownObjectInfo,
} from "@/features/policies/components/cedar-object-info.ts";
import { cedarObjectsData } from "@/features/policies/components/cedar-objects-data.ts";
import { cedarEntityHint, findCedarObject } from "@/features/policies/utils/cedar-objects.ts";
import { entityAt } from "@/features/policies/utils/cedar-tree.ts";

import type { CodeEditorHoverInfo } from "@/components/ui/code-editor";
import type { CedarObjects } from "@/features/policies/utils/cedar-objects.ts";
import type { CedarEntity } from "@/features/policies/utils/cedar-tree.ts";
import type { EditorState } from "@uiw/react-codemirror";

// What the editor tells about the action, the group or the object under the pointer, for codeEditorHover.
// The name after an ID belongs to its object.
export function cedarHover(
  state: EditorState,
  position: number,
  side: -1 | 1,
): CodeEditorHoverInfo | undefined {
  const source = state.doc.toString();
  const tree = syntaxTree(state);
  const objects = cedarObjectsData.read(state);

  let found = entityAt(tree, source, position, side);
  // While the user edits, an unknown object has a warning on its ID, whose message shows there.
  const hasWarning =
    !state.readOnly &&
    found !== undefined &&
    findCedarObject(objects, found.entity) === "unknown" &&
    position >= found.to - `"${found.entity.id}"`.length;
  if (found === undefined && side === 1) {
    const before = entityAt(tree, source, position, -1);
    if (before?.to === position && cedarEntityHint(objects, before.entity) !== undefined) {
      found = before;
    }
  }
  const content = found && !hasWarning && entityInfo(objects, found.entity);
  return found && content ? { from: found.from, to: found.to, content } : undefined;
}

// Nothing is told about an entity that nothing can be said about, such as one whose list hasn't loaded.
function entityInfo(objects: CedarObjects, entity: CedarEntity): HTMLElement | null {
  const { type, id } = entity;
  if (type === "Action") {
    return cedarActionInfo(id);
  }
  // It's the only one of its type, and no list has it.
  if (type === "Anonymous" && id === "anonymous") {
    return cedarObjectInfo(type, { id });
  }
  const object = findCedarObject(objects, entity);
  if (object === undefined) {
    return null;
  }
  return object === "unknown" ? cedarUnknownObjectInfo(entity) : cedarObjectInfo(type, object);
}
