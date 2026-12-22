import type { ReactNode } from "react";

import styles from "@/components/layouts/detail-layout.module.css";

type DetailLayoutProps = {
  // The object's title, the page's <h1>, at the top of the main column.
  title: ReactNode;
  // The object's properties, usually a PropertyList; without one, as on the create page of an object
  // that has none yet, the main column takes the whole width.
  sidebar?: ReactNode;
  // The main column's body below the title, such as the object's description and its tabs: the
  // layout stacks them.
  children?: ReactNode;
};

// The body of a details page, below its PageHeader, as Plane's: from --lg the main column (the
// title, then the body) at the start and a fixed-width sidebar of properties at the end; below it
// one column, in the order title, sidebar, body, so that the properties show before a long body.
// --lg, not --md, since the app's side menu takes room from --md.
export function DetailLayout({ title, sidebar, children }: DetailLayoutProps) {
  const hasSidebar = sidebar !== undefined;

  return (
    <div className={hasSidebar ? `${styles.layout} ${styles.withSidebar}` : styles.layout}>
      <div className={styles.title}>{title}</div>
      {hasSidebar && <div className={styles.sidebar}>{sidebar}</div>}
      {children !== undefined && <div className={styles.body}>{children}</div>}
    </div>
  );
}
