import test from "node:test";
import assert from "node:assert/strict";
import type { Summary, Inspection } from "../../../issuance/pages/invoices/api";
import type { Row } from "./runs-api";
import { contractDocuments, matchingDocument, matchesInspection } from "./workspace";

const period = "2027-01";
const row = { customer:"buyer", contract:"cloud", candidates:[{id:"charge"}] } as Row;
const doc = { period, customer_id:"buyer", contract:"cloud", candidate:"charge", draft:"doc", digest:"digest", total:"42.00", scale:2, currency:"USD" } as Summary;

test("link only one document for the selected month, customer, contract and calculation", () => {
  assert.equal(matchingDocument(period,row,[doc,{...doc,contract:"other"}]),doc);
  for (const key of ["period","customer_id","contract","candidate"]) {
    assert.equal(matchingDocument(period,row,[{...doc,[key]:"other"}]),undefined);
  }
  assert.equal(matchingDocument(period,row,[doc,{...doc,draft:"other"}]),undefined);
  assert.equal(matchingDocument(period,{...row,candidates:[]},[doc]),undefined);
  assert.equal(matchingDocument(period,{...row,candidates:row.candidates.concat(row.candidates)},[doc]),undefined);
});

test("reject changed invoice identity, digest or monetary fields before actions", () => {
  const inspection = {...doc} as unknown as Inspection;
  assert.ok(matchesInspection(doc,inspection));
  for (const key of ["draft","digest","customer_id","period","currency","scale","total"]) {
    assert.equal(matchesInspection(doc,{...inspection,[key]:"other"}),false);
  }
});

test("list every scoped document without automatically selecting one", () => {
  const another = {...doc, draft:"another", candidate:"older"};
  const records = [doc, {...doc, customer_id:"other"}, {...doc, period:"2026-12"}, {...doc, contract:"other"}, another];
  assert.deepEqual(contractDocuments(period,row,records), [doc,another]);
  assert.equal(matchingDocument(period,row,records),undefined);
});
