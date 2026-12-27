import { cedarInfo, code } from "@/features/policies/components/cedar-info.ts";
import { cedarActionDetails } from "@/features/policies/utils/cedar-action-details.ts";
import { m } from "@/paraglide/messages.js";

// What the editor shows about an action or an action group, or null for an unknown one.
export function cedarActionInfo(id: string): HTMLElement | null {
  const details = cedarActionDetails(id);
  if (details === undefined) {
    return null;
  }
  return cedarInfo(
    details.description.map(({ text, isCode }) => (isCode ? code(text) : text)),
    details.facts.map(({ label, values, more }) => ({
      label,
      value: [
        ...values.flatMap((text, index) => (index === 0 ? [code(text)] : [", ", code(text)])),
        ...(more > 0 ? [` ${m.cedarActionMore({ count: more })}`] : []),
      ],
    })),
  );
}
