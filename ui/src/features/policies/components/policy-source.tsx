import { useId } from "react";

import { m } from "@/paraglide/messages.js";

import styles from "@/features/policies/components/policy-source.module.css";

type PolicySourceProps = {
  // The policy's Cedar source, as the API holds it.
  source: string;
};

// A policy's Cedar source on its page, under a section heading: read-only, in the monospace font,
// with its line breaks and indentation as written. A long line scrolls instead of wrapping, since
// Cedar's layout is the author's.
export function PolicySource({ source }: PolicySourceProps) {
  const headingId = useId();

  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <h2 id={headingId} className={styles.heading}>
        {m.policySource()}
      </h2>
      {/* The block scrolls, so the keyboard needs to reach it. */}
      {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a scrollable region must be focusable (axe: scrollable-region-focusable) */}
      <pre className={styles.source} tabIndex={0}>
        <code>{source}</code>
      </pre>
    </section>
  );
}
