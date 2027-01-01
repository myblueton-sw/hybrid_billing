import {createRequire} from "node:module";
import {readFileSync} from "node:fs";
import {join} from "node:path";
import assert from "node:assert/strict";

const {chromium}=createRequire(import.meta.url)(process.env.HB_PROJECTION_QA_PLAYWRIGHT);
const [base,db,login,password,id,key,currency,out,draftOnly]=JSON.parse(readFileSync(0,"utf8"));
assert.equal(typeof draftOnly,"boolean");
assert.equal(draftOnly,process.env.HB_ODOO_DRAFT_ONLY==="1");
assert.match(base,/^http:\/\/127\.0\.0\.1:\d+$/);
assert.match(db,/^hyb566(kr|ae|sa|us)$/);
const browser=await chromium.launch({headless:false,executablePath:process.env.HB_PROJECTION_QA_CHROMIUM});
try{
 const page=await browser.newPage({viewport:{width:1440,height:960}});
 page.setDefaultTimeout(25000);
 await page.route("**/*",r=>r.request().url().startsWith(base+"/")?r.continue():r.abort());
 await page.goto(base+"/web/login?db="+db);
 await page.locator("#login").fill(login);
 await page.locator("#password").fill(password);
 await page.locator("form.oe_login_form button[type=submit]").first().click();
 await page.waitForURL(/\/odoo/);
 await page.goto(base+"/odoo/account.move/"+id);
 const approve=page.locator("button[name=action_hb_approve]:visible");
 await approve.waitFor();
 await page.getByText(key,{exact:true}).first().waitFor();
 assert.equal(await page.locator("button[name=action_post]:visible").count(),0);
 await page.screenshot({path:join(out,currency+"-draft.png")});
 if(draftOnly){
  await page.locator(".o_statusbar_status button[data-value=draft].o_arrow_button_current").waitFor();
  console.log("PASS",currency,"draft received",id);
 }else{
  await approve.click();
  await page.locator(".modal-footer .btn-primary").first().click();
  await page.locator(".o_statusbar_status button[data-value=posted].o_arrow_button_current").waitFor();
  await approve.waitFor({state:"hidden"});
  await page.screenshot({path:join(out,currency+"-posted.png")});
  console.log("PASS",currency,"browser approval");
 }
}finally{await browser.close()}
