import styles from "@/features/policies/components/cedar-info.module.css";

// The parts of what the editor tells about something, as DOM nodes: CodeMirror's tooltips take no React
// elements.

export type CedarFact = { label: string; value: ReadonlyArray<Node | string> };

// A sentence, if there's one, and a line for each fact.
export function cedarInfo(
  description: ReadonlyArray<Node | string>,
  facts: ReadonlyArray<CedarFact>,
): HTMLElement {
  const info = element("div", styles.info);
  if (description.length > 0) {
    const sentence = element("p", styles.description);
    sentence.append(...description);
    info.append(sentence);
  }
  const list = element("dl", styles.facts);
  for (const { label, value } of facts) {
    const term = element("dt", styles.label);
    term.append(label);
    const values = element("dd", styles.values);
    values.append(...value);
    list.append(term, values);
  }
  info.append(list);
  return info;
}

export function code(text: string): HTMLElement {
  const created = element("code", styles.code);
  created.append(text);
  return created;
}

function element(name: string, className?: string): HTMLElement {
  const created = document.createElement(name);
  created.className = className ?? "";
  return created;
}
