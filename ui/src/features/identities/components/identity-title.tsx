import { Badge } from "@/components/ui/badge";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/identities/components/identity-title.module.css";

type IdentityTitleProps = {
  name: string;
  // The signed-in identity, which a badge marks.
  isYou: boolean;
  // Whether the identity is disabled, which a badge marks; false if the actor can't read it.
  isDisabled: boolean;
};

// An identity's name in its row of the list, which ends in an ellipsis when it's too long, and
// after it the "You" badge on the signed-in identity's and the "Disabled" badge on a disabled one's.
export function IdentityTitle({ name, isYou, isDisabled }: IdentityTitleProps) {
  return (
    <span className={styles.title}>
      <span className={styles.name}>{name}</span>
      {isYou && <Badge variant="accent">{m.identityYou()}</Badge>}
      {isDisabled && <Badge variant="warning">{m.identityDisabled()}</Badge>}
    </span>
  );
}
