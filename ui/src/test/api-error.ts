// The error that the generated client rejects promise with: the response's status and its problem.
// It fails the test if promise resolves.
export async function errorOf(promise: Promise<unknown>) {
  try {
    await promise;
  } catch (error) {
    return error as { status?: number; info?: Record<string, unknown> };
  }
  throw new Error("expected the request to fail");
}
