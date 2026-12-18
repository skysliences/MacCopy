// Render the packaged document using an isolated, synthetic clipboard bridge.
// Run from windows/ with Node, Playwright and Chromium installed.
const { chromium } = require('playwright');
const assert = require('node:assert/strict');
const os = require('node:os');
const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const { pathToFileURL } = require('node:url');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'maccopy-ui-'));
const file = path.join(dir,'index.html');
execFileSync('go',['test','-count=1','-run','^TestDocument$','.'],{
  env:{...process.env, MACCOPY_UI_TEST_FILE:file},stdio:'inherit'
});

async function main(){
  const browser = await chromium.launch({executablePath:process.env.CHROME_PATH || undefined});
  try {
    const page = await browser.newPage({viewport:{width:500,height:424},deviceScaleFactor:2,colorScheme:'dark',locale:'zh-CN'});
    const errors=[];
    page.setDefaultTimeout(4000);
    page.on('pageerror',e=>{errors.push(e.message);console.error(e);});
    page.on('console',msg=>{if(msg.type()==='error'){errors.push(msg.text());console.error(msg.text());}});
    page.on('request',r=>{if(/^https?:/.test(r.url())) errors.push('external request');});
    await page.addInitScript(()=>{
      const settings={theme:'system',setup:false,consent:false,paused:false,directory:'C:\\Users\\Demo\\AppData\\Local\\MacCopy',
        text:true,rich:true,files:true,images:true,ocr:true,autoPaste:false,plain:false,shortcut:'Ctrl+Shift+C',sort:'last',
        mode:'exact',patterns:'',apps:'',daily:5000,launchAtLogin:false,showFloatingIcon:true,floatingIconSize:48,
        floatingIconTransparency:30};
      const sample=['MacCopy · Design notes','周末旅行计划 · 订好周六的车票','https://developer.apple.com/swift/','#4254DE','核对新版图标的字体和配色','上午 10:30 在图书馆见','https://github.com/skysliences/MacCopy'];
      const times=['10:05','09:55','09:39','08:47','08:43','16:26','15:31'];
      let entries=sample.map((snippet,i)=>{
        const t = new Date(); t.setDate(t.getDate() - Number(i>4));
        const [h,m] = times[i].split(':');
        const last=t.setHours(h,m,0,0);
        return {id:i+1,kind:'text',title:'',snippet,first:last,last,count:1,source:'C:\\Windows\\notepad.exe',pin:i===0?'d':''};
      });
      window.sent = [];
      window.chrome ||= {};
      window.chrome.webview = {postMessage(raw){
        const r=JSON.parse(raw);
        window.sent.push(r);
        queueMicrotask(()=>{
          const event=(event,value)=>window.receive({event,value});
          const x=entries.find(x=>x.id===r.id);
          let value;
          switch(r.op){
            case 'ready':event('init',{settings,root:settings.directory});event('open','');return;
            case 'apply': Object.assign(settings,r.settings);event('settings',settings);break;
            case 'pause':settings.paused=!settings.paused;event('settings',settings);break;
            case 'list':value={page:{items:entries.filter(x=>x.snippet.includes(r.query.text)).sort((a,b)=>Number(!!b.pin)-Number(!!a.pin)),more:!r.query.text && r.query.weeks===1}};break;
            case 'detail':value={text:x.snippet,ocr:'',image:''};break;
            case 'pins':value=entries.map(x=>x.pin).filter(Boolean);break;
            case 'pin':x.pin=r.key;break;
            case 'edit':x.title=r.title;x.snippet=r.text;break;
            case 'delete':entries=entries.filter(x=>!r.ids.includes(x.id));break;
            case 'clear':entries=entries.filter(x=>x.pin && !r.all);break;
          }
          if(r.seq)window.receive({seq:r.seq,value});
        });
      }};
    });
    await page.goto(pathToFileURL(file).href);
    const screenshot = async name => {
      await page.screenshot({path:path.join(dir,name+'.png')});
      assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth && document.body.scrollHeight<=innerHeight));
    };
    const item = n => page.locator('#item-'+n);
    const click = text => page.getByText(text,{exact:true}).first().click();
    await page.waitForSelector('#consent');
    assert.equal(await page.isChecked('#consent'),false);
    await screenshot('welcome');
    await page.check('#consent');
    await click('继续');
    await page.setViewportSize({width:450,height:580});
    await page.emulateMedia({colorScheme:'light'});
    await page.mouse.move(2,2);
    await page.waitForSelector('.selected');
    await screenshot('timeline');
    assert.equal(await page.locator('.selected').getAttribute('id'),'item-2');
    await page.fill('#query','旧搜索');
    await page.evaluate(()=>{
      window.receive({event:'hidden'});
      window.receive({event:'hover'});
    });
    await item(2).waitFor();
    assert.equal(await page.inputValue('#query'),'');
    assert.equal(await page.locator('#query:focus').count(),0);
    await page.evaluate(()=>window.receive({event:'focus'}));
    assert.equal(await page.locator('#query:focus').count(),1);
    await page.emulateMedia({colorScheme:'dark'});
    await page.setViewportSize({width:318,height:580});
    await screenshot('compact');
    await page.keyboard.down('Shift');
    assert(await page.locator('footer').evaluate(el=>el.scrollWidth<=el.clientWidth+2));
    await page.keyboard.up('Shift');
    await page.fill('#query','车票');
    await page.waitForSelector('mark');
    assert.equal(await page.locator('.item').count(),1);
    await page.keyboard.press('Escape');
    await item(3).waitFor();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    assert.deepEqual(await page.evaluate(()=>window.sent.findLast(x=>x.op==='copy').ids),[3]);
    await page.keyboard.press('Alt+p');
    await page.waitForFunction(()=>window.sent.some(x=>x.op==='pin'&&x.id===3));
    await page.keyboard.press('Control+Space');
    await page.setViewportSize({width:810,height:580});
    await page.waitForSelector('#preview pre');
    await screenshot('preview');
    await page.keyboard.press('F2');
    await page.fill('dialog textarea','<img src="http://invalid.test">');
    await click('完成');
    await page.waitForSelector('#preview pre');
    assert.equal(await item(3).locator('img').count(),0);
    await page.keyboard.press('Control+Space');
    await page.setViewportSize({width:510,height:580});
    await page.click('#storage');
    await page.waitForSelector('#page');
    await screenshot('storage');
    for(const title of ['隐私','外观','忽略','通用']) await click(title);
    const startup = page.getByRole('checkbox',{name:'开机启动',exact:true});
    const applied = () => page.evaluate(()=>window.sent.filter(x=>x.op==='apply').map(x=>x.settings.launchAtLogin));
    assert.equal(await startup.isChecked(),false);
    await startup.check();
    await page.locator('.actions').getByText('取消',{exact:true}).click();
    assert.deepEqual(await applied(),[false]);
    await page.click('#status');
    await page.waitForSelector('#status.paused');
    await page.click('#settings');
    assert.equal(await startup.isChecked(),false);
    await startup.check();
    await click('保存');
    await page.click('#settings');
    assert.equal(await startup.isChecked(),true);
    await page.mouse.move(2,2);
    await screenshot('general');
    await startup.uncheck();
    await click('保存');
    await page.click('#settings');
    assert.equal(await startup.isChecked(),false);
    assert.deepEqual(await applied(),[false,true,false]);
    const floating = page.getByRole('checkbox',{name:'显示悬浮图标',exact:true});
    const size = page.getByRole('slider',{name:'图标大小',exact:true});
    const transparency = page.getByRole('slider',{name:'图标透明度',exact:true});
    const sample = page.getByRole('img',{name:'悬浮图标预览'});
    const verifySize = async px => {
      assert.equal(await size.inputValue(), String(px));
      assert.equal(await page.locator('.floating-size output').textContent(),px+' px');
      const box = await sample.boundingBox();
      assert.deepEqual([box.width,box.height],[px,px]);
    };
    const verifyTransparency = async percent => {
      assert.equal(await transparency.inputValue(),String(percent));
      assert.equal(await page.locator('.floating-transparency output').textContent(),percent+'%');
      assert.equal(await sample.evaluate(el=>Number(getComputedStyle(el).opacity)),(100-percent)/100);
    };
    await click('外观');
    assert.equal(await floating.isChecked(),true);
    assert.equal(await size.isEnabled(),true);
    assert.equal(await transparency.isEnabled(),true);
    await verifySize(48);
    await verifyTransparency(30);
    await page.mouse.move(2,2);
    await screenshot('appearance');
    await size.press('Home');
    await verifySize(24);
    await size.press('End');
    await verifySize(96);
    await transparency.press('Home');
    await verifyTransparency(0);
    await transparency.press('End');
    await verifyTransparency(90);
    await transparency.press('ArrowLeft');
    await verifyTransparency(89);
    assert(await page.locator('#page').evaluate(el=>el.scrollHeight<=el.clientHeight+1 && el.scrollWidth<=el.clientWidth+1));
    await size.press('ArrowLeft');
    await verifySize(95);
    await floating.uncheck();
    assert.equal(await size.isDisabled(),true);
    assert.equal(await transparency.isDisabled(),true);
    await verifyTransparency(89);
    await page.locator('.actions').getByText('取消',{exact:true}).click();
    assert.deepEqual(await applied(),[false,true,false]);
    await page.click('#settings');
    await click('外观');
    assert.equal(await floating.isChecked(),true);
    await verifySize(48);
    await verifyTransparency(30);
    await size.press('ArrowRight');
    await transparency.press('ArrowRight');
    await verifyTransparency(31);
    await floating.uncheck();
    await click('保存');
    assert.equal(await page.evaluate(()=>window.sent.findLast(x=>x.op==='apply').settings.floatingIconTransparency),31);
    await page.click('#settings');
    await click('外观');
    assert.equal(await floating.isChecked(),false);
    assert.equal(await size.isDisabled(),true);
    assert.equal(await transparency.isDisabled(),true);
    await verifySize(49);
    await verifyTransparency(31);
    await floating.check();
    assert.equal(await size.isEnabled(),true);
    assert.equal(await transparency.isEnabled(),true);
    await verifyTransparency(31);
    await transparency.press('Home');
    await click('保存');
    assert.equal(await page.evaluate(()=>window.sent.findLast(x=>x.op==='apply').settings.floatingIconTransparency),0);
    await page.click('#settings');
    await click('外观');
    assert.equal(await floating.isChecked(),true);
    await verifySize(49);
    await verifyTransparency(0);
    await page.locator('.actions').getByText('取消',{exact:true}).click();
    await page.waitForSelector('#status.paused');
    await page.click('#more');
    await page.waitForSelector('#more',{state:'hidden'});
    // On macOS a physical Ctrl+click is interpreted as a right-click.
    await item(4).dispatchEvent("click", {ctrlKey:true});
    assert.equal(await page.locator(".selected").count(),2);
    await page.keyboard.press('Alt+Delete');
    await page.locator('dialog .danger').click();
    await page.click('#clear');
    await page.locator('dialog .danger').click();
    await page.waitForFunction(()=>document.querySelectorAll('.item').length===2);
    await page.click('#clear',{modifiers:['Shift']});
    await page.locator('dialog .danger').click();
    await page.waitForSelector('#empty');
    assert.deepEqual(errors,[]);
    console.log('Passed. Preview directory',dir);
  } finally {await browser.close();}
}
console.log('UI test directory',dir);
main().catch(err=>{console.error(err);process.exitCode=1;});
