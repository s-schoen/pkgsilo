import IconChevronRight from "@tabler/icons-react/icons/IconChevronRight";
import { Button as AriaButton } from "react-aria-components/Button";
import { Disclosure as AriaDisclosure, DisclosurePanel } from "react-aria-components/Disclosure";

import type { ReactNode } from "react";
import type { DisclosureProps as AriaDisclosureProps } from "react-aria-components/Disclosure";

import styles from "@/components/ui/disclosure/disclosure.module.css";

type DisclosureProps = Omit<AriaDisclosureProps, "children" | "className" | "style"> & {
  // The line that always shows, and that expands and collapses the content: a message.
  title: string;
  // The content, which shows while it's expanded.
  children: ReactNode;
};

// A line that expands to more about it, collapsed at first unless defaultExpanded is set:
// <Disclosure title={m.dashboardUnsigned({ count })}><ul>…</ul></Disclosure>.
export function Disclosure({ title, children, ...props }: DisclosureProps) {
  return (
    <AriaDisclosure {...props} className={styles.disclosure}>
      <AriaButton slot="trigger" className={styles.trigger}>
        <span className={styles.title}>{title}</span>
        <IconChevronRight aria-hidden className={styles.icon} />
      </AriaButton>
      <DisclosurePanel className={styles.panel}>
        <div className={styles.content}>{children}</div>
      </DisclosurePanel>
    </AriaDisclosure>
  );
}
