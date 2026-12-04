import { test } from "node:test";
import assert from "node:assert/strict";
import { validPeriod, grouped, hoursMinutes, megajoulesOfJoules, megajoulesOfMicro, previousUTCDay, seconds, shiftDecimal } from "./format";

test("moving the decimal point is exact and never goes through a float", () => {
  assert.equal(megajoulesOfMicro("288000000000"), "0.288");
  assert.equal(megajoulesOfMicro("1"), "0.000000000001");
  assert.equal(megajoulesOfMicro("123456789012345678901234567890"), "123,456,789,012,345,678.90123456789");
  assert.equal(megajoulesOfMicro("0"), "0");
  assert.equal(megajoulesOfJoules("1234567.5"), "1.2345675");
  assert.equal(megajoulesOfJoules("9007199254740993000000"), "9,007,199,254,740,993");
  assert.equal(shiftDecimal("-1500", 3), "-1.5");
  assert.equal(shiftDecimal("-0", 3), "0");
  assert.equal(shiftDecimal("1e3", 3), "");
  assert.equal(megajoulesOfMicro(""), "");
});

test("seconds group exactly and read as hours and minutes", () => {
  assert.equal(seconds(86400), "86,400");
  assert.equal(hoursMinutes(86400), "24 h 0 min");
  assert.equal(hoursMinutes(90061), "25 h 1 min 1 s");
  assert.equal(grouped("371085174374400"), "371,085,174,374,400");
  assert.equal(grouped("0012.50"), "12.50");
  assert.equal(seconds(1.5), "");
});

test("the default usage window is the previous whole UTC day", () => {
  assert.deepEqual(previousUTCDay(new Date("2026-12-04T00:30:00+09:00")), { from: "2026-12-02T00:00:00Z", to: "2026-12-03T00:00:00Z" });
  assert.deepEqual(previousUTCDay(new Date("2026-03-01T23:59:59Z")), { from: "2026-02-28T00:00:00Z", to: "2026-03-01T00:00:00Z" });
});

test("a usage period is two whole UTC stamps with From before To", () => {
  assert.equal(validPeriod("2026-12-03T00:00:00Z", "2026-12-04T00:00:00Z"), true);
  assert.equal(validPeriod("2026-12-04T00:00:00Z", "2026-12-04T00:00:00Z"), false);
  assert.equal(validPeriod("2026-12-05T00:00:00Z", "2026-12-04T00:00:00Z"), false);
  assert.equal(validPeriod("2026-12-03T00:00:00+09:00", "2026-12-04T00:00:00Z"), false);
  assert.equal(validPeriod("2026-02-30T00:00:00Z", "2026-03-04T00:00:00Z"), false);
  assert.equal(validPeriod("2026-12-03", "2026-12-04"), false);
});
