import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup as render } from "react-dom/server";
import { CostSummary, CostDrivers } from "./PortfolioCostSummary";
import type { Panel } from "./portfolio-model";

function panel(month: string, trace = {}) {
  return {
    t: (en: string) => en,
    data: {
      Month: month,
      Trace: {
        PreviousMonth: "2026-01",
        Arrivals: 0,
        Departures: 0,
        Moves: 0,
        Allocation: 0,
        Other: 0,
        Matched: 0,
        RateEffect: 0,
        ...trace,
      },
    },
  } as unknown as Panel;
}

test("keep zero balances, no fictitious previous month or inferred charge", () => {
  const result = render(
    <CostSummary
      p={panel("2025-11")}
      items={[
        ["Cost", 0, 500],
        ["Charge", 0],
      ]}
    />,
  );
  assert.match(result, /0\.00/);
  assert.doesNotMatch(result, /5\.00|pc-prior/);
  const second = render(
    <CostSummary
      p={panel("2026-02")}
      items={[
        ["Cost", 4927, 4537],
        ["Charge", 3942],
      ]}
    />,
  );
  assert.match(second, /45\.37.*\+3\.90.*\+8\.6%/);
  assert.equal(second.match(/pc-prior/g)?.length, 1);
});

test("omit empty movement categories and unavailable usage while retaining actual effects", () => {
  assert.equal(render(<CostDrivers {...panel("2026-02")} />), "");
  const changed = render(
    <CostDrivers
      {...panel("2026-02", {
        Other: 390,
        Departures: 1,
        Usage: 90,
        RateEffect: -10,
      })}
    />,
  );
  assert.match(changed, /\+3\.90/);
  assert.match(changed, /Removed/);
  assert.match(changed, /−0\.10/);
  assert.doesNotMatch(changed, /Added|Moved within|Usage estimate|0\.90/);
});
