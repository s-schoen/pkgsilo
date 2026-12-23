import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { sessionsCollection } from "@/features/identities/api/sessions-collection.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";

// Ends sessions of the identity identityId, for its page's Sessions tab: it deletes each one from
// sessionsCollection in a transaction of its own, which removes it at once and sends the delete to
// the API, and resolves once the API has answered for every one. A failed one, a denied one (403)
// too, comes back alone. A toast reports the outcome: the count of the ended ones, "Ended n of m"
// when some failed, or the failure when none was ended.
export function useEndSessions(identityId: string) {
  const collection = useDbClient().collection(sessionsCollection(identityId));

  return useCallback(
    async (sessions: Array<SessionResponse>) => {
      const results = await Promise.allSettled(
        sessions.map(async ({ id }) => collection.delete(id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = sessions.length;
      const ended = count - failures.length;
      if (failures.length === 0) {
        showToast({ title: m.sessionsEnded({ count }), variant: "success" });
      } else if (ended > 0) {
        showToast({ title: m.sessionsEndedPartly({ ended, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden ? m.sessionsEndForbidden({ count }) : m.sessionsEndFailed({ count }),
          variant: "danger",
        });
      }
    },
    [collection],
  );
}
