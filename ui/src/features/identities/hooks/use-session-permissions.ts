import { useCallback } from "react";

import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// Reading sessions, which the permissions list without owner tells, since the owner list holds no
// reads of what an identity may own many of. The route's loader loads the sessions only with it
// (preloadSessions).
export const sessionReadAction = "session:read" satisfies Action;

// What the signed-in identity may do to one session.
export type SessionPermissions = {
  canEnd: boolean;
};

// What the signed-in identity may do with the sessions of identities, as named booleans for the JSX:
// canRead, whether the identity page shows the Sessions tab, which errs toward yes (the API then
// lists none), and of(session) for one session, from its allowedActions. It's the only place with
// the session action strings, and it folds in the UI's own rule: the current session can't be ended
// in the list, since signing out does that, and none can until the UI knows which one that is.
export function useSessionPermissions() {
  const { can } = usePermissions();
  const currentSessionId = useGetCurrentSession().data?.data.data.id;

  const canRead = can(sessionReadAction);
  const of = useCallback(
    (session: SessionResponse): SessionPermissions => ({
      canEnd:
        currentSessionId !== undefined &&
        session.id !== currentSessionId &&
        allows(session, "session:delete"),
    }),
    [currentSessionId],
  );

  return { canRead, of };
}
