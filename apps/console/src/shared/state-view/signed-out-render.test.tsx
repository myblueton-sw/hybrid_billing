import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { SignedOut, signInHref, PreviewLabel, requeryBlock, isSignedOut, Denied, isDenied } from "./SignedOut";
import { guidance, misc, titles } from "./copy";
import { ServiceContext, type ServiceSession } from "../../service/context";

const at = { search: "?lang=ko&qa=1", hash: "#/home?lang=ko" };

test("the sign-in link is a relative reference that switches to service mode and keeps the language and the route", () => {
  assert.equal(signInHref("ko", at), "?lang=ko&qa=1&service=api#/home?lang=ko");
  assert.equal(signInHref("ar", { search: "", hash: "#/allocations" }), "?service=api&lang=ar#/allocations");
  assert.equal(signInHref("en", { search: "?service=local&lang=ko", hash: "" }), "?service=api&lang=en");
  const hostile: { pathname: string; search: string; hash: string } = { pathname: "//evil.example", search: "?lang=en", hash: "#/home" };
  const href = signInHref("en", hostile);
  assert.ok(href.startsWith("?"));
  assert.equal(new URL(href, "https://console.example/app/").origin, "https://console.example");
  assert.equal(href.includes("evil.example"), false);
});

test("without a session the state says signed out, links to sign-in and never offers retry", () => {
  for (const [l, i] of [["en", 0], ["ko", 1], ["ar", 2]] as const) {
    const html = renderToStaticMarkup(createElement(SignedOut, { l, at }));
    assert.match(html, /data-kind="signed-out"/);
    assert.ok(html.includes(titles["signed-out"][i]));
    assert.ok(html.includes(guidance["signed-out"][i]));
    assert.ok(html.includes(misc.signIn[i]));
    assert.match(html, /<a class="service-button-link" href="\?lang=[a-z]+&amp;qa=1&amp;service=api#\/home\?lang=ko">/);
    assert.equal(/<button/.test(html), false);
    assert.equal(/service_unavailable|retry|다시 조회|Refresh/i.test(html), false);
    assert.match(html, /id="signed-out-title"/);
    assert.ok(renderToStaticMarkup(createElement(PreviewLabel, { l })).includes(misc.preview[i]));
  }
});

test("inside a service session the state says the session ended and hands the loss to the service shell", () => {
  const service = (endSession?: () => void): ServiceSession => ({
    session: { user: "u", workspace: "w", role: "admin", login: "a@example.invalid", csrf: "c" },
    signOut: () => undefined,
    endSession,
  });
  for (const [l, i] of [["en", 0], ["ko", 1], ["ar", 2]] as const) {
    const html = renderToStaticMarkup(createElement(ServiceContext.Provider, { value: service(() => undefined) }, createElement(SignedOut, { l, at })));
    assert.match(html, /data-kind="session-ended"/);
    assert.ok(html.includes(titles["session-ended"][i]));
    assert.ok(html.includes(guidance["session-ended"][i]));
    assert.ok(html.includes(misc.signInAgain[i]));
    assert.equal(/<a /.test(html), false);
    assert.equal(/service=api/.test(html), false);
    assert.match(html, /<button type="button">/);
    assert.notEqual(titles["session-ended"][i], titles["signed-out"][i]);
  }
});

test("requery controls are blocked only while signed out and point at the reason", () => {
  assert.deepEqual(requeryBlock(false), {});
  assert.deepEqual(requeryBlock(true), { "aria-disabled": true, "aria-describedby": "signed-out-title", "data-blocked": "signed-out" });
  assert.equal(isSignedOut("unauthenticated"), true);
  assert.equal(isSignedOut({ code: "unauthenticated" }), true);
  assert.equal(isSignedOut({ code: "scope_denied" }), false);
  assert.equal(isSignedOut(null), false);
});

test("a refused permission has its own denied state with no retry and no raw code", () => {
  for (const [l, i] of [["en", 0], ["ko", 1], ["ar", 2]] as const) {
    const html = renderToStaticMarkup(createElement(Denied, { l, target: "Received files" }));
    assert.match(html, /data-kind="denied"/);
    assert.ok(html.includes(misc.readAction[i]));
    assert.ok(html.includes("Received files"));
    assert.equal(html.includes(misc.missing[i]), false);
    assert.ok(html.includes(titles.denied[i]));
    assert.ok(html.includes(misc.readDenied[i]));
    assert.equal(html.includes(guidance.denied[i]), false);
    assert.match(html, /role="alert"/);
    assert.equal(/<button|service_unavailable|permission_denied/.test(html), false);
    const overview = renderToStaticMarkup(createElement(Denied, { l, target: "Overview", guidance: misc.overviewDenied }));
    assert.ok(overview.includes(misc.overviewDenied[i]));
  }
  assert.equal(isDenied("permission_denied"), true);
  assert.equal(isDenied({ code: "scope_denied" }), true);
  assert.equal(isDenied("service_unavailable"), false);
  assert.equal(isDenied("unauthenticated"), false);
});
