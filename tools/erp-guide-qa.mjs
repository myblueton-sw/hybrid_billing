import assert from "node:assert/strict";
import {createRequire} from "node:module";
import {mkdir,writeFile} from "node:fs/promises";

const {chromium}=createRequire(import.meta.url)(process.env.HB_PROJECTION_QA_PLAYWRIGHT);
const out=process.env.HB_ERP_GUIDE_OUTPUT;
await mkdir(out,{recursive:true});
let input="";
for await(const chunk of process.stdin)input+=chunk;
const {url,login,password}=JSON.parse(input);
const browser=await chromium.launch({headless:process.env.HB_COUNTRY_QA_HEADED!=="1",executablePath:process.env.HB_PROJECTION_QA_CHROMIUM});
try{
 for(const lang of ["ko","en","ar"])for(const width of [1440,390]){
  const page=await browser.newPage({viewport:{width,height:960},permissions:["clipboard-read","clipboard-write"]});
  page.setDefaultTimeout(8000);
  const errors=[];
  page.on("pageerror",e=>errors.push(e.name));
  try{
   await page.goto(url+"/?service=api&lang="+lang+"#/connections?lang="+lang);
   await page.locator("#signin-email").fill(login);
   await page.locator("#signin-password").fill(password);
   await page.locator(".service-submit").click();
   await page.locator(".cloud-area").waitFor();
   assert.equal(await page.locator(".erp-guide-link,.cloud-area .erp-guide").count(),0);
   await page.screenshot({path:out+"/"+lang+"-"+width+"-connections.png"});
   const help=page.locator(".planning-help summary");
   if(await help.isVisible()){
    await help.click();
    await page.locator("[data-guide-entry=help]").click();
   }else{
    await page.locator('button[aria-haspopup=menu]:visible').last().click();
    await page.getByRole("menuitem",{name:({en:"Administrator guide",ko:"관리자 이용 가이드",ar:"دليل المسؤول"})[lang]}).click();
   }
   await page.locator(".guide-layout").waitFor();
   const select=page.locator(".guide-layout select");
   assert.equal(await select.locator("option").count(),4);
   assert.equal(await page.locator(".guide-layout nav button").count(),4);
   const topic=async i=>{
    if(await select.isVisible())await select.selectOption(String(i));
    else await page.locator(".guide-layout nav button").nth(i).click();
   };
   for(const i of [1,2,3,0])await topic(i);
   const summary=page.locator(".odoo-setup > summary");
   await summary.waitFor();
   assert.equal(await page.locator(".erp-guide-body").isVisible(),false);
   assert.ok(await summary.evaluate(e=>e.getBoundingClientRect().height>=44 && e.offsetWidth>=e.parentElement.clientWidth-1 && getComputedStyle(e.parentElement).borderTopWidth==="1px"));
   await page.screenshot({path:out+"/"+lang+"-"+width+"-guide.png"});
   await page.keyboard.press("Tab");
   await summary.focus();
   assert.ok(await summary.evaluate(e=>getComputedStyle(e).outlineStyle!=="none"));
   await page.keyboard.press("Enter");
   await page.locator(".erp-guide-body").waitFor();
   await page.screenshot({path:out+"/"+lang+"-"+width+".png"});
   assert.equal(await page.locator(".erp-guide li").count(),8);

   assert.equal(await summary.evaluate(e=>getComputedStyle(e).direction),lang==="ar"?"rtl":"ltr");

   const groups=page.locator(".erp-examples details");
   assert.equal(await groups.count(),3);
   for(let i=0;i<3;i++){
    const group=groups.nth(i);
    await group.locator("summary").click();
    await group.locator("button").click();
    await page.waitForFunction(i=>document.querySelectorAll(".erp-examples [role=status]")[i].textContent.length>0,i);
    const json=JSON.parse(await page.evaluate(()=>navigator.clipboard.readText()));
    assert.equal((json.Scope??json).Provider,"odoo19");
    assert.equal(await group.locator("pre").getAttribute("dir"),"ltr");
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   }
   assert.ok(await page.locator(".erp-guide code").evaluateAll(items=>items.every(e=>getComputedStyle(e).direction==="ltr"&&e.scrollWidth<=e.clientWidth)));
   await page.screenshot({path:out+"/"+lang+"-"+width+"-expanded.png",fullPage:true});
   if(width===1440){
    const instructions=await page.locator(".erp-guide-body").evaluate(element=>{
     const copy=element.cloneNode(true);
     copy.querySelectorAll("button,[role=status]").forEach(el=>el.remove());
     return copy.outerHTML;
    });
    await writeFile(out+"/"+lang+".html",instructions);
   }
   await page.keyboard.press("Escape");
   assert.equal(await page.locator(".erp-guide-body").isVisible(),false);
   assert.deepEqual(errors,[]);
   console.log(lang,width,"guide passed");
  }catch(e){
   console.log(lang,width,new URL(page.url()).hash.split("?")[0],e.name,e.stack.split("\n").find(v=>v.includes("erp-guide-qa")));
   await page.screenshot({path:out+"/failure.png"});
   throw e;
  }finally{await page.close()}
 }
}finally{await browser.close()}
