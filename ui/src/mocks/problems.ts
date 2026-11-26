import { HttpResponse } from "msw";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";

// The outcome of a store's operation or of reading a request: its value, or the problem that the
// API answers instead.
export type StoreResult<T> = { ok: true; value: T } | { ok: false; problem: Problem };

// The response of a problem, as the API answers one.
export function problemResponse(problem: Problem) {
  return HttpResponse.json(problem, {
    status: problem.status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

const problemTypeBase = "https://pkgsilo/problems/";

// The JSON Pointer to the request body's member field, in URI fragment form, as the API's
// validation errors locate a member (core/request).
export function memberPointer(field: string): string {
  return `#/${field}`;
}

// The API's problems that every endpoint may answer (core/envelope, core/request).
export const unauthorized: Problem = { type: "about:blank", title: "Unauthorized", status: 401 };

export const forbidden: Problem = { type: "about:blank", title: "Forbidden", status: 403 };

// The 403 with the detail that a feature's endpoints give it.
export function forbiddenWith(detail: string): Problem {
  return { ...forbidden, detail };
}

// The 404 of an identity that doesn't exist or that the actor may not read, which the endpoints of
// the resources it owns answer too (feature/identity/api).
export const identityNotFound: Problem = {
  type: `${problemTypeBase}identity-not-found`,
  title: "Identity not found",
  status: 404,
  detail: "The identity does not exist.",
};

export function fieldsDenied(fields: ReadonlyArray<string>): Problem {
  return {
    type: `${problemTypeBase}fields-denied`,
    title: "Fields denied",
    status: 403,
    detail: "The request body sets members that the caller may not set.",
    errors: fields.map((field) => ({
      pointer: memberPointer(field),
      detail: "may not be set by the caller",
    })),
  };
}

export function invalidBody(errors: Array<ValidationError>): Problem {
  return {
    type: `${problemTypeBase}invalid-body`,
    title: "Invalid request body",
    status: 422,
    detail: "The request body contains invalid members.",
    errors,
  };
}

// The 400 of a body that the API can't decode into its request type.
export const badRequest: Problem = {
  type: "about:blank",
  title: "Bad Request",
  status: 400,
  detail: "The request body must be a JSON object.",
};
