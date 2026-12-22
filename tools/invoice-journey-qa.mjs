import {createRequire} from 'node:module';
import {mkdir} from 'node:fs/promises';
import assert from 'node:assert/strict';

const {chromium}=createRequire(import.meta.url)(process.env.HB_PROJECTION_QA_PLAYWRIGHT);
const output=process.env.HB_INVOICE_OUTPUT;
await mkdir(output,{recursive:true});
let input='';
for await(const chunk of process.stdin)input+=chunk;
const packet=JSON.parse(input);
const url=packet.origin;
assert.equal(new URL(url).hostname,'127.0.0.1');
const browser=await chromium.launch({executablePath:process.env.HB_PROJECTION_QA_CHROMIUM});
let page,stage='open';
async function open(cookie,route){
 const context=await browser.newContext({viewport:{width:1440,height:960},locale:'en-US'});
 await context.addCookies([{...cookie,url,httpOnly:true,sameSite:'Strict'}]);
 page=await context.newPage();
 page.setDefaultTimeout(9000);
 await page.goto(url+'/?service=api&lang=en#/'+route+'&lang=en');
}
const button=name=>page.getByRole('button',{name,exact:true});
const shot=name=>page.screenshot({path:output+'/'+name+'.png'});
async function action(name){
 stage=name;
 await page.getByLabel('Reason for this action',{exact:true}).fill('Synthetic invoice verification');
 await button(name).click();
}
try{
 if(packet.operator){
  await open(packet.operator,'invoices?period='+encodeURIComponent(packet.period)+'&customer='+encodeURIComponent(packet.customer));
  stage='invoice list';
  await page.locator('a[href^="#/invoices/'+packet.draft+'?"]:visible').first().click();
  stage='issue eligibility';
  const record=page.locator('#i01-record');
  await record.waitFor();
  await shot('approved-invoice');
  await record.click();
  stage='record issued';
  const form=page.locator('[data-command="bill_run.issue_complete"]');
  await form.locator('textarea').fill('Record synthetic approved invoice');
  await form.locator('button[type=submit]').click();
  await form.locator('.pv-send').click();
  await page.getByText('Recorded as issued',{exact:true}).first().waitFor();
  await shot('issued');
 }else{
  await open(packet.submitter,'approvals?view=history&approval-q='+encodeURIComponent(packet.request));
  stage='approved final';
  await page.locator('[data-b09-record="'+packet.request+'"]:visible').click();
  stage='check draft';
  await button('Check draft prerequisites').click();
  await page.getByLabel('Document language').selectOption('en');
  await action('Create draft');
  await button('Inspect retained draft').click();
  await page.waitForURL(/draft-id=/);
  const id=new URLSearchParams(new URL(page.url()).hash.split('?')[1]).get('draft-id');
  assert.ok(id);
  await open(packet.reviewer,'approvals?view=drafts&draft-id='+encodeURIComponent(id));
  stage='review terms';
  await page.getByRole('radio').first().check();
  await action('Save review');
  await button('Approve draft').waitFor();
  await action('Approve draft');
  await page.locator('.b09-draft-detail').getByText('Draft approved',{exact:true}).first().waitFor();
  await shot('reviewed');
  stage='draft to invoice';
  await page.getByRole('link',{name:'View customer invoice'}).click();
  await page.waitForURL(url=>url.hash.startsWith('#/invoices/'+id+'?'));
 }
}catch(error){
 if(page)await shot(packet.operator?'issue-stop':'draft-stop');
 console.error(stage,error.name,await page?.locator('main').innerText().then(x=>x.slice(-650)).catch(()=>''));
 process.exitCode=1;
}finally{await browser.close();}
