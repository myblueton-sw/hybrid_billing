import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

test("the header session cluster names the workspace and user in full and keeps the sign-out hooks", async () => {
  const { default: SessionCluster } = await import("./SessionCluster");
  const session = { user: "admin@example.invalid", workspace: "sample-workspace", role: "admin", login: "admin@example.invalid", csrf: "x" };
  for (const [l, signOut] of [["en", "Sign out"], ["ko", "로그아웃"], ["ar", "تسجيل الخروج"]] as const) {
    const html = renderToStaticMarkup(createElement(SessionCluster, { l, session, onSignOut: () => undefined }));
    assert.match(html, /^<div class="service-session header-session">/);
    assert.match(html, /<bdi dir="ltr" title="sample-workspace">sample-workspace<\/bdi>/);
    assert.match(html, /class="service-session-item service-session-user" title="admin@example.invalid"><bdi dir="ltr">admin@example.invalid<\/bdi>/);
    assert.ok(html.endsWith(`<button type="button" class="header-control service-signout">${signOut}</button></div>`), html);
  }
});
