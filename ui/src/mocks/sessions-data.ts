import { adminId, idOf, readerId, selfId } from "@/mocks/identities-data.ts";

// A session as the mock API stores it: its response's fields, all of them.
export type SessionRecord = {
  id: string;
  identityId: string;
  createdAt: string;
  lastSeenAt: string;
  expiresAt: string;
  clientIp: string | null;
  userAgent: string;
};

// A fixed session, its times in hours before now.
type FixedSession = {
  created: number;
  lastSeen: number;
  clientIp: string | null;
  userAgent: string;
};

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:145.0) Gecko/20100101 Firefox/145.0";
const safari =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1";
const edge =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0";

const fixed: Record<string, ReadonlyArray<FixedSession>> = {
  [adminId]: [
    { created: 20, lastSeen: 0.7, clientIp: "192.0.2.17", userAgent: firefox },
    { created: 9, lastSeen: 0.3, clientIp: "2001:db8::4a:17", userAgent: safari },
    { created: 2, lastSeen: 0.9, clientIp: null, userAgent: "" },
  ],
  [readerId]: [{ created: 5, lastSeen: 0.5, clientIp: "198.51.100.8", userAgent: edge }],
  [selfId]: [
    { created: 15, lastSeen: 0.8, clientIp: "203.0.113.40", userAgent: safari },
    { created: 3, lastSeen: 0.2, clientIp: "203.0.113.41", userAgent: firefox },
  ],
  [idOf("grace.hopper")]: [
    { created: 7, lastSeen: 0.4, clientIp: "192.0.2.99", userAgent: "curl/8.17.0" },
  ],
};

// The time hours before now, as the API writes it; a negative hours lies in the future.
function hoursBefore(now: Date, hours: number): string {
  return new Date(now.getTime() - hours * 60 * 60 * 1000).toISOString();
}

// The sessions that the mock API starts with, besides the one that it's signed in with
// (session.ts), in the order the API lists them: by login. Each ends a day after its login, as the
// API's default has it; most identities have none.
export function fixedSessions(now: Date): Array<SessionRecord> {
  let n = 0;
  return Object.entries(fixed)
    .flatMap(([identityId, sessions]) =>
      sessions.map(({ created, lastSeen, clientIp, userAgent }) => {
        n += 1;
        return {
          id: `00000000-0000-4000-8000-${String(n).padStart(12, "0").replace(/^0/, "e")}`,
          identityId,
          createdAt: hoursBefore(now, created),
          lastSeenAt: hoursBefore(now, lastSeen),
          expiresAt: hoursBefore(now, created - 24),
          clientIp,
          userAgent,
        };
      }),
    )
    .toSorted((a, b) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id));
}
