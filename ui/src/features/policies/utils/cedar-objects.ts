import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import { descendants, finishedEntity } from "@/features/policies/utils/cedar-tree.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarEntity, CedarTree } from "@/features/policies/utils/cedar-tree.ts";

// An object that a policy can name. A name that the signed-in identity may not read is missing.
export type CedarObject = {
  id: string;
  // An identity's display name.
  name?: string;
  // Only an identity has one.
  username?: string;
};

// The objects by entity type, then by id. A type is missing while its list hasn't loaded, if that failed,
// if the signed-in identity may not list it, and if it has no list that the editor uses, as Anonymous.
export type CedarObjects = ReadonlyMap<string, ReadonlyMap<string, CedarObject>>;

// Stands for the policies as a whole, as in the check of policy:readSchema.
const allPoliciesId = "00000000-0000-0000-0000-000000000000";

// The object that an entity names, "unknown" if its list lacks it, or undefined if nothing can be said.
export function findCedarObject(
  objects: CedarObjects,
  { type, id }: CedarEntity,
): CedarObject | "unknown" | undefined {
  const list = objects.get(type);
  // An empty id is one that's still to come.
  if (list === undefined || id === "" || (type === "Policy" && id === allPoliciesId)) {
    return undefined;
  }
  return list.get(id) ?? "unknown";
}

// The name that an object shows by, unless the signed-in identity may not read it.
export function cedarObjectName({ name, username }: CedarObject): string | undefined {
  return name ?? username;
}

// The text that shows after an entity: the name of its object, or that it's unknown.
export function cedarEntityHint(objects: CedarObjects, entity: CedarEntity): string | undefined {
  const object = findCedarObject(objects, entity);
  return object === "unknown" ? m.cedarObjectUnknown() : object && cedarObjectName(object);
}

// The entity types that a source names an entity of.
export function namedEntityTypes(source: string): ReadonlySet<string> {
  const entities = descendants(cedarLanguage.parser.parse(source).topNode, "Entity");
  return new Set(entities.flatMap((node) => finishedEntity(node, source)?.type ?? []));
}

// The names of the objects, each right after the entity that names it.
export function cedarNameHints(
  tree: CedarTree,
  source: string,
  objects: CedarObjects,
): Array<{ position: number; text: string }> {
  return descendants(tree.topNode, "Entity").flatMap((node) => {
    const entity = finishedEntity(node, source);
    const text = entity && cedarEntityHint(objects, entity);
    return text === undefined ? [] : [{ position: node.to, text }];
  });
}
