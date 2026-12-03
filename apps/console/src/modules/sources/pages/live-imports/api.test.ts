import { test } from "node:test";
import assert from "node:assert/strict";
import { request, ServiceError } from "./api";
test("unchanged server evidence excludes transient request IDs", async () => {
  const original = globalThis.fetch;
  let count = 0;
  try {
    globalThis.fetch = async () =>
      new Response(
        JSON.stringify({ workspace: "a", request_id: String(++count) }),
      );
    const signal = new AbortController().signal;
    assert.deepEqual(
      await request("/profile", signal),
      await request("/profile", signal),
    );
  } finally {
    globalThis.fetch = original;
  }
});
test("server failure retains request identity and does not become empty success", async () => {
  const original = globalThis.fetch;
  try {
    globalThis.fetch = async () =>
      new Response(
        JSON.stringify({ error: "scope_denied", request_id: "request-7" }),
        { status: 403 },
      );
    await assert.rejects(
      () => request("", new AbortController().signal),
      (e: unknown) =>
        e instanceof ServiceError &&
        e.code === "scope_denied" &&
        e.requestId === "request-7",
    );
  } finally {
    globalThis.fetch = original;
  }
});
async function refusal(response: () => Response) {
  const original = globalThis.fetch;
  try {
    globalThis.fetch = async () => response();
    await request("", new AbortController().signal);
    return null;
  } catch (e) {
    return e instanceof ServiceError ? e : null;
  } finally {
    globalThis.fetch = original;
  }
}
test("a gate refusal for a missing session is named unauthenticated, with or without a body", async () => {
  const coded = await refusal(() => new Response(JSON.stringify({ code: "unauthenticated", retry: false, next_action: "obtain_new_access_answer", request_id: "req-9" }), { status: 401 }));
  assert.equal(coded?.code, "unauthenticated");
  assert.equal(coded?.requestId, "req-9");
  assert.equal((await refusal(() => new Response("", { status: 401 })))?.code, "unauthenticated");
  assert.equal((await refusal(() => new Response("null", { status: 401 })))?.code, "unauthenticated");
  assert.equal((await refusal(() => new Response(JSON.stringify({ error: "scope_denied" }), { status: 401 })))?.code, "unauthenticated");
  assert.equal((await refusal(() => new Response(JSON.stringify({ code: "unauthenticated" }), { status: 400 })))?.code, "unauthenticated");
});
test("other refusals keep their existing mapping", async () => {
  assert.equal((await refusal(() => new Response(JSON.stringify({ code: "csrf_refused", request_id: "r" }), { status: 403 })))?.code, "service_unavailable");
  assert.equal((await refusal(() => new Response(JSON.stringify({ error: "scope_denied" }), { status: 403 })))?.code, "scope_denied");
  assert.equal((await refusal(() => new Response(JSON.stringify({ code: "permission_denied", request_id: "r" }), { status: 403 })))?.code, "permission_denied");
  assert.equal((await refusal(() => new Response(JSON.stringify({ code: "permission_denied" }), { status: 409 })))?.code, "service_unavailable");
  assert.equal((await refusal(() => new Response(JSON.stringify({ code: "dependency_unavailable" }), { status: 503 })))?.code, "service_unavailable");
  assert.equal((await refusal(() => new Response("<html>bad gateway</html>", { status: 502 })))?.code, "service_unavailable");
  assert.equal((await refusal(() => new Response("", { status: 503 })))?.code, "service_unavailable");
  const original = globalThis.fetch;
  try {
    globalThis.fetch = async () => { throw new TypeError("network"); };
    await assert.rejects(() => request("", new AbortController().signal), (e: unknown) => e instanceof ServiceError && e.code === "service_unavailable");
  } finally {
    globalThis.fetch = original;
  }
});
test("a 401 with an HTML body is unauthenticated and a successful null body is not a crash", async () => {
  assert.equal((await refusal(() => new Response("<html>sign in</html>", { status: 401, headers: { "content-type": "text/html" } })))?.code, "unauthenticated");
  const original = globalThis.fetch;
  try {
    globalThis.fetch = async () => new Response("null");
    assert.equal(await request("", new AbortController().signal), null);
  } finally {
    globalThis.fetch = original;
  }
});
