// Synthetic device settings only; no personal learning data.
const {chromium}=require('playwright');
const http=require('node:http'), fs=require('node:fs/promises'), path=require('node:path'), assert=require('node:assert/strict');
let config={logicalProcessors:16,defaultThreads:4,threads:4,calibrated:false,samples:null,testedAt:''}, failSave=false, running=false;
const server=http.createServer(async(req,res)=>{
 res.setHeader('Content-Type','application/json');
 if(req.url==='/styles.css'){res.setHeader('Content-Type','text/css');res.end(await fs.readFile(path.join(__dirname,'../app/styles.css')));return;}
 if(req.url==='/transcription-settings.js'){res.setHeader('Content-Type','text/javascript');res.end(await fs.readFile(path.join(__dirname,'../app/transcription-settings.js')));return;}
 if(req.url==='/api/transcription/benchmark'){
  running=true;req.on('close',()=>{running=false});
  setTimeout(()=>{if(res.destroyed)return;config={...config,threads:8,calibrated:true,testedAt:new Date().toISOString(),samples:[{threads:1,milliseconds:12000},{threads:4,milliseconds:6000},{threads:8,milliseconds:4000}]};running=false;res.end(JSON.stringify(config));},450);return;
 }
 if(req.method==='PUT'){
  let raw='';for await(const c of req)raw+=c;
  if(failSave){res.statusCode=500;res.end(JSON.stringify({error:'synthetic save failure'}));return;}
  const {threads}=JSON.parse(raw);config.threads=threads||4;
 }
 if(req.url==='/api/transcription/performance'){res.end(JSON.stringify(config));return;}
 res.setHeader('Content-Type','text/html; charset=utf-8');
 const html=await fs.readFile(path.join(__dirname,'../app/index.html'),'utf8');
 const start=html.indexOf('<section class="page settings-page" data-page="settings">');
 const settings=html.slice(start,html.indexOf('<section class="page" data-page="guide">',start)).replace('class="page settings-page"','class="page settings-page is-active"');
 res.end('<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="/styles.css"><main style="padding:24px">'+settings+'<script src="/transcription-settings.js" defer></script></main>');
});
(async()=>{
 await new Promise(r=>server.listen(0,'127.0.0.1',r));
 const browser=await chromium.launch({channel:process.env.ELP_BROWSER_CHANNEL==='bundled'?undefined:'chrome',headless:true});
 try{
  const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const base=`http://127.0.0.1:${server.address().port}`;await page.goto(base);
  await page.waitForFunction(()=>document.querySelector('#benchmarkTranscription').disabled===false);
  assert.equal(await page.locator('#transcriptionPerformanceLevel').isDisabled(),true);
  await page.locator('#benchmarkTranscription').click();await page.locator('#cancelTranscriptionBenchmark').click();
  await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceResult').textContent.includes('测速已停止'));
  assert.equal(config.threads,4);assert.equal(config.calibrated,false);
  await page.locator('#benchmarkTranscription').click();
  await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceResult').textContent.includes('测速完成'));
  assert.equal(config.threads,8);
  const setLevel=async n=>{await page.locator('#transcriptionPerformanceLevel').evaluate((el,n)=>{el.value=n;el.dispatchEvent(new Event('input'));el.dispatchEvent(new Event('change'));},n);};
  await setLevel(0);await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceResult').textContent.includes('已保存到本机'));
  assert.equal(config.threads,1);
  await page.reload();await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceInfo').textContent.includes('当前使用 1 线程'));
  failSave=true;await setLevel(2);await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceResult').textContent.includes('保存失败'));
  assert.equal(await page.locator('#transcriptionPerformanceLevel').inputValue(),'0');assert.equal(config.threads,1);
  failSave=false;await page.locator('#resetTranscriptionPerformance').click();await page.waitForFunction(()=>document.querySelector('#transcriptionPerformanceResult').textContent.includes('已恢复'));
  assert.equal(config.threads,4);assert.equal(config.samples.length,3);
  for(const width of [360,768,1440,2560]){
   await page.setViewportSize({width,height:1000});
   assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
   const layout=await page.locator('.settings-card').evaluateAll(cards=>cards.map(el=>{const r=el.getBoundingClientRect();return {x:r.x,y:r.y,right:r.right,bottom:r.bottom,width:r.width}}));
   assert.equal(layout.length,4);
   for(let i=1;i<layout.length;i++){assert.ok(layout[i].y>=layout[i-1].bottom,'settings sections must stack, without peer-column gaps');assert.equal(layout[i].x,layout[0].x);}
   assert.ok(layout[0].width<=1440,'settings must keep a readable maximum width');
   await page.screenshot({path:path.join(__dirname,`../dist/settings-full-${width}.png`),fullPage:true});
  }
  await page.setViewportSize({width:1440,height:1000});
  await page.locator('.settings-page').evaluate(el=>{el.style.maxWidth='620px'});
  const split=await page.locator('#aiSettings').evaluate(el=>({heading:el.querySelector('.panel-title').getBoundingClientRect().bottom,content:el.querySelector('.field').getBoundingClientRect().top}));
  assert.ok(split.content>=split.heading,'fields must follow the original section heading');
  await page.locator('.settings-page').evaluate(el=>{el.style.maxWidth=''});
  const styleCheck=await page.evaluate(()=>{
   const make=(className,markup)=>{const node=document.createElement('section');node.className=className;node.innerHTML=markup;document.body.append(node);return node};
   const reference=make('panel settings-card','<div class="panel-title"><h3>Reference</h3></div><label class="field"><input></label><button class="button button-secondary">Reference</button>');
   const same=(a,b,props)=>props.every(p=>getComputedStyle(a)[p]===getComputedStyle(b)[p]);
   const actual=document.querySelector('#aiSettings');
   const result={title:same(actual.querySelector('h3'),reference.querySelector('h3'),['fontFamily','fontSize','fontWeight']),button:same(document.querySelector('#benchmarkTranscription'),reference.querySelector('button'),['fontFamily','fontSize','padding','borderRadius']),input:same(document.querySelector('#aiBaseUrl'),reference.querySelector('input'),['fontFamily','fontSize','padding','borderRadius']),card:same(actual,reference,['backgroundColor','borderRadius','padding','boxShadow'])};
   reference.remove();return result;
  });
  assert.ok(Object.values(styleCheck).every(Boolean),'settings must inherit the existing shared component styles: '+JSON.stringify(styleCheck));
  await page.screenshot({path:path.join(__dirname,'../dist/transcription-performance-settings.png'),fullPage:true});
  assert.deepEqual(errors,[]);console.log('Transcription settings: benchmark, cancel, persistence/reload, save rollback, default reset and responsive controls passed.');
 }finally{await browser.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
