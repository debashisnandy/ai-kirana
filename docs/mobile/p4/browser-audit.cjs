/** Browser verification of the real exported mobile app; never injects auth or mock UI. */
const { chromium } = require('playwright');
const fs = require('node:fs');
(async () => {
 const browser = await chromium.launch({executablePath:'/usr/bin/chromium-browser',args:['--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream']});
 const context = await browser.newContext({viewport:{width:390,height:844}});
 const page = await context.newPage();
 const events=[];
 page.on('pageerror',e=>events.push({kind:'pageerror',message:e.message}));
 page.on('console',m=>{if(m.type()==='error'||m.type()==='warning') events.push({kind:m.type(),message:m.text()});});
 page.on('requestfailed',r=>events.push({kind:'requestfailed',url:r.url(),error:r.failure()?.errorText}));
 // Route the configured emulator host to the real Docker backend, without changing responses.
 await page.route('http://10.0.2.2:8080/**', async route => {
  const url=route.request().url().replace('http://10.0.2.2:8080','http://backend:8080');
  const response=await route.fetch({url}); await route.fulfill({response});
 });
 try {
  await page.goto('http://galla-mobile-web-check/', {waitUntil:'networkidle',timeout:60000});
  await page.screenshot({path:'/evidence/web-login-390.png',fullPage:true});
  const email=page.getByTestId('login-email');
  await email.waitFor({timeout:15000});
  await email.fill('owner@mondal.store');
  await page.getByTestId('login-password').fill('demo1234');
  await page.getByTestId('login-submit').click();
  await page.waitForTimeout(3000);
  await page.screenshot({path:'/evidence/web-login-result-390.png',fullPage:true});
  events.push({kind:'login-result',url:page.url(),text:await page.locator('body').innerText()});
 } catch(e) {events.push({kind:'blocked',message:e.message});await page.screenshot({path:'/evidence/web-blocked-390.png',fullPage:true});}
 fs.writeFileSync('/evidence/browser-audit.json',JSON.stringify(events,null,2)+'\n');
 console.log(JSON.stringify(events,null,2));
 await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});
