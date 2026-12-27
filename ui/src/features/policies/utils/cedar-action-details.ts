import { describeCedarAction } from "@/features/policies/utils/cedar-action-description.ts";
import { cedarActionGroups, cedarActions } from "@/features/policies/utils/cedar-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarDescriptionPart } from "@/features/policies/utils/cedar-action-description.ts";

// A line about an action, such as the types of its resource.
export type CedarActionFact = {
  label: string;
  values: ReadonlyArray<string>;
  // How many values it leaves out.
  more: number;
};

export type CedarActionDetails = {
  description: ReadonlyArray<CedarDescriptionPart>;
  facts: ReadonlyArray<CedarActionFact>;
};

// A tooltip has no room for all actions of a large group, such as read.
const maxValues = 10;

// What the editor tells about an action or an action group: what it does, and for an action what it applies
// to and its groups, for a group the actions in it. It's undefined for an id that isn't in the schema.
export function cedarActionDetails(id: string): CedarActionDetails | undefined {
  const description = describeCedarAction(id);
  if (description === undefined) {
    return undefined;
  }
  const action = cedarActions.get(id);
  const facts =
    action === undefined
      ? [fact(m.cedarActionActions(), cedarActionGroups.get(id)?.actions ?? [])]
      : [
          fact(m.cedarActionPrincipal(), action.principalTypes),
          fact(m.cedarActionResource(), action.resourceTypes),
          fact(m.cedarActionContext(), [...action.context.keys()]),
          fact(m.cedarActionGroups(), action.groups),
        ];
  return { description, facts: facts.filter(({ values }) => values.length > 0) };
}

function fact(label: string, all: ReadonlyArray<string>): CedarActionFact {
  const values = all.length <= maxValues ? all : all.slice(0, maxValues);
  return { label, values, more: all.length - values.length };
}
