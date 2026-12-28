// Opt-in local Compose check. Two private seats, a fresh login and a file recipient.
const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const crypto = require("node:crypto");
const origin="http://localhost:8080";
const deck=fs.readFileSync("server/api/ws_test.go","utf8").match(/const testDeckCode = "([^"]+)"/)[1];
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.ARCANE_CHROME||undefined});
 const errors=[];
 const login={username:"replay_"+crypto.randomBytes(5).toString("hex"),password:crypto.randomBytes(18).toString("hex")};
 async function pageFor(action,data) {
   const context=await browser.newContext();
   const page=await context.newPage();
   page.setDefaultTimeout(12000);
   page.on("pageerror",e=>errors.push(e.message));
   const res=await page.request.post(origin+"/api/account/"+action,{headers:{Origin:origin},data});
   assert.equal(res.status(),200);
   return page;
 }
 async function watch(page) {
   await page.getByRole("link",{name:"观看回放"}).first().click();
   await page.waitForFunction(()=>document.querySelector(".playback-count")?.innerText.includes("1 / 8"));
   await page.getByLabel("回放进度").press("End");
   await page.locator(".playback-bar strong").waitFor();
 }
 try {
   const a=await pageFor("register",login), b=await pageFor("guest",{});
   const room=(await (await a.request.post(origin+"/api/room/create",{headers:{Origin:origin},data:{}})).json()).room_id;
   for(const [i,p] of [a,b].entries()){
     await p.goto(origin+"/replays.html");
     await p.evaluate(({room,deck,i})=>new Promise((ok,fail)=>{
       window.conn=new WebSocket("ws://localhost:8080/ws?join=frame&room="+room);
       window.send=(action,data={})=>conn.send(JSON.stringify({action,data}));
       conn.onopen=()=>conn.send(JSON.stringify({type:"join",player_name:"Player"+i,deck_code:deck}));
       conn.onmessage=e=>{
         const m=JSON.parse(e.data);
         if(m.type==="joined")ok();
         if(m.type==="error")fail(Error("join failed"));
         if(m.event?.type==="state_sync")window.state=m.event.data;
       };
     }),{room,deck,i});
   }
   for (const p of [a,b])await p.evaluate(()=>send("room_ready",{ready:true}));
   for(const p of [a,b]){
     await p.waitForFunction(()=>window.state?.phase==="mulligan");
     await p.evaluate(()=>send("mulligan",{keep:true}));
   }
   await a.waitForFunction(()=>window.state?.phase==="main");
   const active=await a.evaluate(()=>window.state.current_turn);
   const actor=[a,b][active],other=[b,a][active];
   await actor.waitForFunction(()=>window.state?.phase==="main");
   await actor.evaluate(()=>send("consume",{instance_id:state.you.hero.instance_id}));
   await actor.waitForFunction(()=>window.state.you.elements["气"]>=2);
   await actor.evaluate(()=>send("learn_skill",{instance_id:state.you.skill_pool.find(s=>s.number==="3321002").instance_id,payment:{"气":2}}));
   await actor.waitForFunction(()=>window.state.you.skills.some(s=>s?.number==="3321002"));
   await actor.evaluate(()=>send("end_turn"));
   await other.waitForFunction(i=>window.state.current_turn!==i && window.state.phase==="main",active);
   await other.evaluate(()=>send("consume",{instance_id:state.you.hero.instance_id}));
   await other.waitForFunction(()=>window.state.you.elements["气"]>0);
   await a.evaluate(()=>send("surrender"));
   await b.waitForFunction(()=>window.state?.archived);
   const fresh=await pageFor("login",login);
   await fresh.goto(origin+"/replays.html");
   await fresh.locator("article").getByText("失败",{exact:true}).first().waitFor();
   const row=fresh.locator("article").first();
   assert((await row.innerText()).includes(room));
   await row.getByText("导出",{exact:true}).click();
   const downloading=fresh.waitForEvent("download");
   await row.getByText("确认导出").click();
   const download=await downloading;
   const file=await download.path();
   if(process.env.REPLAY_SAMPLE)await download.saveAs(process.env.REPLAY_SAMPLE);
   const third=await pageFor("guest",{});
   await third.goto(origin+"/replays.html");
   await third.locator(".archive-empty").waitFor();
   await third.locator("input[type=file]").setInputFiles({name:download.suggestedFilename(),mimeType:"application/octet-stream",buffer:fs.readFileSync(file)});
   await third.getByText(/已导入本地收藏/).waitFor();
   await watch(third);
   await watch(fresh);
   await b.goto(origin+"/replays.html");
   await watch(b);
   const slider=b.getByLabel("回放进度");
   await slider.press("Home");
   await slider.press("ArrowRight");
   await slider.press("ArrowRight");
   await b.waitForFunction(()=>document.querySelector(".playback-count")?.innerText.includes("3 / 8"));
   assert.equal(await b.locator(".turn-badge.active").isVisible(),active===1);
   assert.equal(await b.locator(".turn-badge.waiting").isVisible(),active===0);

   await third.goto(origin+"/replays.html?local");
   const href=await third.locator("article a").first().getAttribute("href");
   const id=new URL(href,origin).searchParams.get("replay");
   assert(id);
   for(const [action,data] of [["logout",{}],["login",login]]){
     const res=await third.request.post(origin+"/api/account/"+action,{headers:{Origin:origin},data});
     assert.equal(res.status(),200);
   }
   assert(await third.evaluate(()=>ArcaneReplays.list().then(()=>false,()=>true)));
   await third.reload();
   await third.locator(".archive-empty").waitFor();
   assert(await third.evaluate(id=>ArcaneReplays.load(id).then(()=>false,()=>true),id));
   assert.deepEqual(errors,[]);
   console.log("PASS cloud history, second login, export, local import and playback",fs.statSync(file).size);
 } finally {console.log(errors);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
