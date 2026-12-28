import IconHeartFilled from "@tabler/icons-react/icons/IconHeartFilled";

import { useAppliedColorScheme } from "@/features/appearance/hooks/use-applied-color-scheme.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/appearance/components/franzi-dedication.module.css";

// The dedication in the header, which only the Franzi color scheme shows, with a beating heart.
export function FranziDedication() {
  if (useAppliedColorScheme() !== "franzi") {
    return null;
  }

  return (
    <span className={styles.dedication}>
      {m.franziDedication()}
      <IconHeartFilled className={styles.heart} aria-hidden />
    </span>
  );
}
