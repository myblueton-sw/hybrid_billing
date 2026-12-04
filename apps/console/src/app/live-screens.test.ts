import { test } from "node:test";
import assert from "node:assert/strict";
import { planningScreens } from "../planning/registry";
import { liveScreens } from "./live-screens";
import { producerContext } from "./review-context";
import { screenTabText } from "./ScreenTabLabel";
import { tabs as vmTabs } from "../modules/sources/pages/vm-history/model";

const s06 = planningScreens.find((s) => s.id === "S06")!;
const q = (text: string) => new URLSearchParams(text);

test("S06 chooses the reconciliation service, the input review or the local check by session, object and service", () => {
  const service = liveScreens(s06, "admin", q(""), true, {});
  assert.equal(service.liveReconcile, true);
  assert.equal(service.liveInputReview, false);
  assert.equal(service.liveService, true);
  const review = liveScreens(s06, "admin", q(""), true, { objectId: "sample-input-review" });
  assert.equal(review.liveReconcile, false);
  assert.equal(review.liveInputReview, true);
  const local = liveScreens(s06, "admin", q("service=local"), true, {});
  assert.equal(local.liveReconcile, false);
  assert.equal(local.liveReconciliation, true);
  const signedOut = liveScreens(s06, "admin", q(""), false, {});
  assert.equal(signedOut.liveReconcile, false);
  assert.equal(signedOut.liveInputReview, false);
});

test("no screen selects no live body", () => {
  const none = liveScreens(null, "admin", q(""), true, {});
  assert.equal(none.liveService, false);
  assert.deepEqual(producerContext(none), {});
});

test("the reconciliation service reports its own producer", () => {
  assert.equal(producerContext(liveScreens(s06, "admin", q(""), true, {})).producer, "reconciliation");
});

test("B02 shows the VM history service to a signed-in session and the preview otherwise", () => {
  const b02 = planningScreens.find((s) => s.id === "B02")!;
  const live = liveScreens(b02, "admin", q("view=collection"), true, {});
  assert.equal(live.liveMeters, true);
  assert.equal(live.remaining, false);
  assert.equal(live.liveService, true);
  assert.equal(producerContext(live).producer, "vm-history");
  const preview = liveScreens(b02, "admin", q(""), false, {});
  assert.equal(preview.liveMeters, false);
  assert.equal(preview.remaining, true);
  assert.deepEqual(b02.tabs.map((t) => t.key), [...vmTabs]);
  assert.deepEqual(b02.tabs.map((t) => screenTabText("B02", "en", t)), ["Collection", "Assets", "Daily usage records", "Host energy attribution", "Usage statements", "Profile and capacity"]);
  assert.equal(screenTabText("B02", "ko", b02.tabs[2]), b02.tabs[2].labelKo);
});
