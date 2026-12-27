import { cedarActionDetails } from "@/features/policies/utils/cedar-action-details.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/policies/components/cedar-action-info.module.css";

// What the editor shows about an action or an action group, or null for an unknown one. CodeMirror's
// tooltips take DOM nodes, not React elements.
export function cedarActionInfo(id: string): HTMLElement | null {
  const details = cedarActionDetails(id);
  if (details === undefined) {
    return null;
  }
  const info = element("div", styles.info);
  const description = element("p", styles.description);
  description.append(
    ...details.description.map(({ text, isCode }) => (isCode ? code(text) : text)),
  );
  const facts = element("dl", styles.facts);
  for (const { label, values, more } of details.facts) {
    const term = element("dt", styles.label);
    term.append(label);
    const value = element("dd", styles.values);
    value.append(
      ...values.flatMap((text, index) => (index === 0 ? [code(text)] : [", ", code(text)])),
    );
    if (more > 0) {
      value.append(` ${m.cedarActionMore({ count: more })}`);
    }
    facts.append(term, value);
  }
  info.append(description, facts);
  return info;
}

function element(name: string, className?: string): HTMLElement {
  const created = document.createElement(name);
  created.className = className ?? "";
  return created;
}

function code(text: string): HTMLElement {
  const created = element("code", styles.code);
  created.append(text);
  return created;
}
