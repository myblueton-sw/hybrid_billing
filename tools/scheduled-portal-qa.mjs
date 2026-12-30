import assert from "node:assert/strict";
import {createRequire} from "node:module";
import {mkdir,readFile} from "node:fs/promises";

const output=process.env.HB_COUNTRY_QA_OUTPUT;
const {chromium}=createRequire(import.meta.url)(process.env.HB_PROJECTION_QA_PLAYWRIGHT);
await mkdir(output,{recursive:true});
let packet="";
for await(const chunk of process.stdin) packet+=chunk;
const {url,login,password,cases}=JSON.parse(packet);
const [invoice]=cases.Issued;
const currency=invoice.Currency;
const headed=process.env.HB_COUNTRY_QA_HEADED==="1";
const browser=await chromium.launch({headless:!headed,executablePath:process.env.HB_PROJECTION_QA_CHROMIUM,slowMo:headed?30:0});
async function verify(lang,width){
 const page=await browser.newPage({viewport:{width,height:900}});
 page.setDefaultTimeout(8000);
 const errors=[];
 page.on("pageerror",error=>errors.push(error.name));
 page.on("response",r=>{if(r.status()>=400&&r.url().startsWith(url+"/api/")&&!r.url().endsWith("/session")){const path=new URL(r.url()).pathname;if(r.status()!==404||path!=="/api/v1/auth/demo")errors.push([r.status(),path])}});
 try{
  if(headed)await page.bringToFront();
  await page.goto(url+"/?service=api&lang="+lang+"#/portal/overview?lang="+lang);
  await page.locator("#signin-email").fill(login);
  await page.locator("#signin-password").fill(password);
  const [response]=await Promise.all([page.waitForResponse(r=>r.url()===url+"/api/v1/portal/invoices"),page.locator(".service-submit").click()]);
  assert.equal(response.status(),200);
  const data=await response.json();
  assert.deepEqual(data.invoices,[invoice]);
  assert.deepEqual(Object.keys(data.csv_documents),[invoice.Number]);
  const detail=page.locator("#customer-invoice");
  await detail.waitFor();
  await page.locator('nav a[href*="portal/documents"]').click();
  await page.locator('nav a[aria-current="page"][href*="portal/documents"]').waitFor();
  await detail.waitFor();
  await page.mouse.move(1,1);
  assert.equal(await page.locator(".recipient").getAttribute("dir"),lang==="ar"?"rtl":"ltr");
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  assert.deepEqual(await detail.locator("dl dd").allTextContents(),[invoice.Issuer,invoice.Number,invoice.Issued]);
  const amounts=[...invoice.Lines.map(line=>line.Amount),invoice.Tax,invoice.Total];
  const visible=await detail.locator("tbody td,tfoot td").allTextContents();
  assert.deepEqual(visible.map(s=>s.replace(/[,\s]/g,"")),amounts.map(n=>n+currency));
  await page.screenshot({path:output+"/"+currency+"-"+lang+"-"+width+".png",fullPage:true});
  const [file]=await Promise.all([page.waitForEvent("download"),detail.locator(".recipient-download").click()]);
  assert.equal(file.suggestedFilename(),"invoice-"+invoice.Number+".csv");
  const rows=(await readFile(await file.path(),"utf8")).trim().split("\r\n").slice(1).map(row=>row.split(","));
  assert.deepEqual(rows.map(row=>row[10]),amounts);
  assert.deepEqual(rows.map(row=>row[8]),[...invoice.Lines.map(()=>"Line"),"Tax","Total"]);
  assert.deepEqual(rows.slice(0,-2).map(row=>row[9]),invoice.Lines.map(line=>line.Service));
  for(const row of rows)assert.deepEqual(row.slice(0,6),[invoice.Number,invoice.Issuer,data.recipient,invoice.Period,invoice.Issued,currency]);
  await page.locator(".recipient header button").click();
  await page.locator("#signin-email").waitFor();
  assert.deepEqual(errors,[]);
  console.log(currency,lang,width,"scheduled invoice and CSV passed");
 }catch(error){
  console.log(currency,lang,width,error.name,error.stack.split("\n").find(v=>v.includes("scheduled-portal-qa.mjs")));
  throw error;
 }finally{await page.close()}
}
try{
 for(const lang of ["ko","en","ar"])for(const width of [1440,390])await verify(lang,width);
}finally{await browser.close()}
