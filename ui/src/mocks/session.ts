import { personaIds, personaOf } from "@/mocks/personas.ts";
import { createSessionsStore } from "@/mocks/sessions-store.ts";

import type { Actor, Persona } from "@/mocks/personas.ts";
import type { SessionRecord } from "@/mocks/sessions-data.ts";
import type { SessionsStore } from "@/mocks/sessions-store.ts";

// The session of the mock API: signed in as a persona, or signed out. It's one of the store's
// sessions, so that ending it there signs out too.
export type MockSession = {
  // The signed-in identity, or undefined when signed out.
  actor: () => Actor | undefined;
  // The session that it's signed in with, or undefined when signed out.
  current: () => SessionRecord | undefined;
  // Signs in as the persona whose username is username, with a new session, and returns it; any
  // other username signs nobody in, as a wrong password wouldn't, and returns undefined.
  signIn: (username: string) => Actor | undefined;
  signOut: () => void;
  // Ends every session of the identity with this id, which signs it out if it's the signed-in one.
  endAll: (identityId: string) => void;
};

// A session of sessions that starts signed in as the admin, so that the UI needs no sign-in.
export function createMockSession(sessions: SessionsStore = createSessionsStore()): MockSession {
  const start = (persona: Persona) => {
    const actor: Actor = { id: personaIds[persona], persona };
    return { actor, sessionId: sessions.create(actor.id, navigator.userAgent).id };
  };
  let signedIn: { actor: Actor; sessionId: string } | undefined = start("admin");
  const current = () => signedIn && sessions.get(signedIn.actor.id, signedIn.sessionId);
  const signOut = () => {
    if (signedIn !== undefined) {
      sessions.remove(signedIn.actor.id, signedIn.sessionId);
      signedIn = undefined;
    }
  };

  return {
    actor: () => (current() === undefined ? undefined : signedIn?.actor),
    current,
    signIn: (username) => {
      signOut();
      const persona = personaOf(username);
      signedIn = persona === undefined ? undefined : start(persona);
      return signedIn?.actor;
    },
    signOut,
    endAll: sessions.removeAll,
  };
}
