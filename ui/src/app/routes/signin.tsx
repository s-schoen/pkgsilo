import { createFileRoute, redirect } from "@tanstack/react-router";
import { z } from "zod/v4";

import { getGetCurrentSessionQueryOptions } from "@/api/gen/client/sessions/sessions.ts";
import { LoadErrorWindow } from "@/components/errors/load-error.tsx";
import { SignInPage } from "@/features/session/components/sign-in-page.tsx";
import { safeRedirectTarget } from "@/features/session/utils/redirect-target.ts";
import { signInNotices } from "@/features/session/utils/sign-in-notice.ts";

// The page to go to after the sign-in, which safeRedirectTarget checks, and why the user has to sign
// in (signInNotices); a malformed one is dropped.
const searchSchema = z.object({
  redirect: z.string().optional().catch(undefined),
  notice: z.enum(signInNotices).optional().catch(undefined),
});

// The sign-in page. A user who is signed in already goes on to the redirect at once. It always asks
// the API, not the cache: after a sign-out or an expiry, the cached session is the one that ended. It
// asks once: a retry of an error would keep the page blank for seconds before the form shows.
export const Route = createFileRoute("/signin")({
  validateSearch: searchSchema,
  beforeLoad: async ({ context, search }) => {
    try {
      await context.queryClient.fetchQuery({ ...getGetCurrentSessionQueryOptions(), retry: false });
    } catch {
      // Not signed in (401), or the API can't tell: the form shows, and a sign-in tells the rest.
      return;
    }
    throw redirect({ href: safeRedirectTarget(search.redirect), replace: true });
  },
  component: SignInPage,
  errorComponent: LoadErrorWindow,
});
