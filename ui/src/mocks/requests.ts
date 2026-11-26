import { badRequest } from "@/mocks/problems.ts";

import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";

// The page size of the API's lists, without a limit, and the largest one (core/request).
const defaultLimit = 50;
const maxLimit = 100;

// A page of a list, as its offset and limit ask for it.
export type PageRequest = { offset: number; limit: number };

// The page that the query asks for, as the API reads offset and limit, or the 400 for invalid ones.
export function parsePage(url: URL): StoreResult<PageRequest> {
  const errors: Array<ValidationError> = [];
  const parse = (parameter: string, fallback: number, min: number, max: number) => {
    const raw = url.searchParams.get(parameter);
    if (raw === null) {
      return fallback;
    }
    const value = Number(raw);
    if (!/^-?\d+$/.test(raw)) {
      errors.push({ parameter, detail: "must be an integer" });
    } else if (value < min) {
      errors.push({ parameter, detail: `must be no less than ${String(min)}` });
    } else if (value > max) {
      errors.push({ parameter, detail: `must be no greater than ${String(max)}` });
    }
    return value;
  };
  const offset = parse("offset", 0, 0, Number.MAX_SAFE_INTEGER);
  const limit = parse("limit", defaultLimit, 1, maxLimit);
  if (errors.length > 0) {
    return {
      ok: false,
      problem: {
        type: "https://pkgsilo/problems/invalid-query",
        title: "Invalid query parameters",
        status: 400,
        detail: "The request contains invalid query parameters.",
        errors,
      },
    };
  }
  return { ok: true, value: { offset, limit } };
}

// The page of all that page asks for, with the API's pagination.
export function pageOf<T>(all: ReadonlyArray<T>, { offset, limit }: PageRequest) {
  const next = offset + limit;
  return {
    data: all.slice(offset, next),
    pagination: { offset, limit, nextOffset: next < all.length ? next : null },
  };
}

// The request's JSON object, or the 400 that the API answers a body that isn't one with.
export async function readBody(request: Request): Promise<StoreResult<Record<string, unknown>>> {
  const failed = { ok: false, problem: badRequest } as const;
  try {
    const body: unknown = await request.json();
    return typeof body === "object" && body !== null && !Array.isArray(body)
      ? { ok: true, value: body as Record<string, unknown> }
      : failed;
  } catch {
    return failed;
  }
}
