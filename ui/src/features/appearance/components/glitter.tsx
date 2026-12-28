import { useAppliedColorScheme } from "@/features/appearance/hooks/use-applied-color-scheme.ts";

import styles from "@/features/appearance/components/glitter.module.css";

const colors = [styles.pink, styles.white, styles.gold];
const sizes = [styles.small, styles.medium, styles.small, styles.large];

const groupCount = 6;
const sparklesPerGroup = 25;

// The sparkles, spread evenly but without a visible pattern: the multiples of these two fractions
// (the R2 sequence) fill a square without clusters, and so does each run of them, which is a group.
// Only the groups twinkle: an animation for each sparkle would keep the browser busy on an idle
// page. The negative delays start each group at another point of its twinkle.
const groups = Array.from({ length: groupCount }, (_group, group) => ({
  id: group,
  style: { animationDelay: `calc(var(--duration-twinkle) * -${group / groupCount})` },
  sparkles: Array.from({ length: sparklesPerGroup }, (_sparkle, sparkle) => {
    const index = group * sparklesPerGroup + sparkle;
    return {
      id: index,
      className: `${styles.sparkle} ${colors[index % colors.length]} ${sizes[index % sizes.length]}`,
      style: {
        insetInlineStart: `${((index * 0.754_877_67) % 1) * 100}%`,
        insetBlockStart: `${((index * 0.569_840_29) % 1) * 100}%`,
      },
    };
  }),
}));

// The glitter of the Franzi color scheme: sparkles that twinkle on the canvas, behind the page, so
// that its surfaces stay calm. Any other scheme has none, and with reduced motion they stand still.
export function Glitter() {
  if (useAppliedColorScheme() !== "franzi") {
    return null;
  }

  return (
    <div className={styles.glitter} aria-hidden data-testid="glitter">
      {groups.map(({ id, style, sparkles }) => (
        <div key={id} className={styles.group} style={style}>
          {sparkles.map((sparkle) => (
            <span key={sparkle.id} className={sparkle.className} style={sparkle.style} />
          ))}
        </div>
      ))}
    </div>
  );
}
