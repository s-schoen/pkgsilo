import { Badge } from "@/components/ui/badge";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/identities/components/session-title.module.css";

type SessionTitleProps = {
  // The session's user agent, or what stands for a missing one (sessionName).
  name: string;
  // The session that the UI itself uses, which a badge marks.
  isCurrent: boolean;
};

// A session's user agent in its row of the Sessions tab, which ends in an ellipsis when it's too
// long, and after it the "This session" badge on the current one's.
export function SessionTitle({ name, isCurrent }: SessionTitleProps) {
  return (
    <span className={styles.title}>
      <span className={styles.name}>{name}</span>
      {isCurrent && <Badge variant="accent">{m.sessionCurrent()}</Badge>}
    </span>
  );
}
