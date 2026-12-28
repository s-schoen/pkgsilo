import { useAppliedColorScheme } from "@/features/appearance/hooks/use-applied-color-scheme.ts";

import styles from "@/features/appearance/components/glitter.module.css";

const colors = [styles.pink, styles.white, styles.gold];
const sizes = [styles.small, styles.medium, styles.small, styles.large];

// The sparkles, spread evenly but without a visible pattern: the multiples of these two fractions
// (the R2 sequence) fill a square without clusters. The negative delays start each one at another
// point of its twinkle.
const sparkles = Array.from({ length: 260 }, (_, index) => ({
  id: index,
  className: `${styles.sparkle} ${colors[index % colors.length]} ${sizes[index % sizes.length]}`,
  style: {
    insetInlineStart: `${((index * 0.754_877_67) % 1) * 100}%`,
    insetBlockStart: `${((index * 0.569_840_29) % 1) * 100}%`,
    animationDelay: `calc(var(--duration-twinkle) * -${(index * 0.618_034) % 1})`,
  },
}));

// The glitter of the Franzi color scheme: sparkles that twinkle on the canvas, behind the page, so
// that its surfaces stay calm. Any other scheme has none, and with reduced motion they stand still.
export function Glitter() {
  if (useAppliedColorScheme() !== "franzi") {
    return null;
  }

  return (
    <div className={styles.glitter} aria-hidden data-testid="glitter">
      {sparkles.map(({ id, className, style }) => (
        <span key={id} className={className} style={style} />
      ))}
    </div>
  );
}
