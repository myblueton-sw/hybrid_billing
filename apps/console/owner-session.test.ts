import { test } from "node:test";
import assert from "node:assert/strict";
import type { IncomingMessage } from "node:http";
import { loginTracker } from "./owner-session";

test("login type follows the exact session, never a previous login or a client hint",()=>{
  const track=loginTracker();
  function exchange(url:string,kind:"private"|"demo",value:string,statusCode=200){
    const req={url,method:url.endsWith("/session")?"GET":"POST",headers:{cookie:"a=b; hb_session="+value}} as IncomingMessage;
    const res={statusCode,headers:{"set-cookie":["hb_session="+value+"; HttpOnly"],"x-hb-login-kind":"demo"}} as unknown as IncomingMessage;
    track(kind,res,req);
    return res.headers["x-hb-login-kind"];
  }
  exchange("/api/v1/auth/login","demo","one");
  exchange("/api/owner/v1/auth/login","private","two");
  exchange("/api/v1/auth/login","demo","three",403);
  const lookup=(v:string)=>exchange("/api/v1/session","demo",v);
  assert.equal(lookup("one"),"demo");
  assert.equal(lookup("two"),"private");
  assert.equal(lookup("three"),undefined);
  exchange("/api/v1/auth/logout","demo","one");
  assert.equal(lookup("one"),undefined);
});
