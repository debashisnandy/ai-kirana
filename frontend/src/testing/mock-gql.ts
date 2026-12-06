import { vi } from "vitest";

interface Call {
  field: string;
  variables: Record<string, unknown>;
}
/** A value, an Error (becomes a GraphQL error), or a function returning either. */
type Reply = unknown;

/**
 * Answers GraphQL calls by root field, e.g. mockGql({ khataLedger: [] }). A `null`
 * for "*" makes every response's `data` null. Returns the calls in order.
 */
export function mockGql(replies: Record<string, Reply>) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body)) as {
        query: string;
        variables: Record<string, unknown>;
      };
      const field = /[{]\s*(\w+)/.exec(body.query)?.[1] ?? "";
      calls.push({ field, variables: body.variables });
      const reply = replies[field];
      const value: unknown =
        typeof reply === "function" ? await reply(body.variables) : reply;
      const code = (value as { code?: unknown } | null)?.code;
      const json =
        value instanceof Error
          ? {
              errors: [
                {
                  message: value.message,
                  ...(typeof code === "string" ? { extensions: { code } } : {}),
                },
              ],
            }
          : { data: replies["*"] === null ? null : { [field]: value } };
      return new Response(JSON.stringify(json), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return calls;
}

/** A reply the test settles by hand, keyed by one of the call's variables. */
export function deferred(by: string) {
  const pending: Record<string, (value: unknown) => void> = {};
  const reply = (variables: Record<string, unknown>) =>
    new Promise((resolve) => (pending[String(variables[by])] = resolve));
  return { pending, reply };
}

/** A GraphQL error reply with an extensions.code, e.g. gqlError("bad", "BAD_USER_INPUT"). */
export function gqlError(message: string, code: string): Error {
  return Object.assign(new Error(message), { code });
}
