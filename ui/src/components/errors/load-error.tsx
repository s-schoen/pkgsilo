import { useRouter, useRouterState } from "@tanstack/react-router";

import { Button } from "@/components/ui/button";
import { m } from "@/paraglide/messages.js";

import styles from "@/components/errors/load-error.module.css";

// The page of a route that failed, since its data couldn't be loaded or its component threw: the
// router shows it in the route's own place, so that the layouts around it stay, with a button that
// loads the route again. The router's default (createAppRouter).
export function LoadError() {
  const router = useRouter();
  const isLoading = useRouterState({ select: (state) => state.isLoading });

  return (
    <div role="alert" className={styles.error}>
      <h1 className={styles.title}>{m.loadFailed()}</h1>
      <p className={styles.hint}>{m.loadFailedHint()}</p>
      <Button
        variant="secondary"
        isPending={isLoading}
        onPress={() => {
          void router.invalidate();
        }}
      >
        {m.tryAgain()}
      </Button>
    </div>
  );
}

// LoadError for a route outside the app's frame, or the one that renders the frame, as when the
// session's check fails: a card on the canvas, in the middle of the window, as the sign-in page.
export function LoadErrorWindow() {
  return (
    <main className={styles.window}>
      <div className={styles.card}>
        <LoadError />
      </div>
    </main>
  );
}
