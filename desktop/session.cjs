const fs = require('node:fs');
const path = require('node:path');

class Account {
  constructor(origin, directory, storage) {
    this.origin = origin;
    this.storage = storage;
    this.file = path.join(directory, 'account.bin');
    this.current = null;
    this.nextRefresh = 0;
  }

  async save(record) {
    const encrypted = await this.storage.encryptStringAsync(JSON.stringify(record));
    fs.writeFileSync(this.file + '.tmp', encrypted);
    fs.renameSync(this.file + '.tmp', this.file);
    this.current = record;
  }

  forget() {
    fs.rmSync(this.file, {force:true});
    this.current = null;
  }

  async restore() {
    if (!fs.existsSync(this.file)) return;
    const encrypted = fs.readFileSync(this.file);
    let decrypted = await this.storage.decryptStringAsync(encrypted);
    if (decrypted.shouldReEncrypt) {
      decrypted = await this.storage.decryptStringAsync(encrypted);
      await this.save(JSON.parse(decrypted.result));
    }
    const record = JSON.parse(decrypted.result);
    if (record.device) {
      this.current = record;
      await this.refresh();
    } else if (record.origin === this.origin && record.expires > Date.now()) {
      this.current = record;
    } else this.forget();
  }

  async request(pathname, body, device) {
    const headers = {Origin:this.origin, 'Content-Type':'application/json'};
    if (device) headers.Authorization = 'Bearer ' + device;
    if (pathname.endsWith('/login') || pathname.endsWith('/register')) headers['X-Arcane-Desktop'] = '1';
    if (this.current?.cookie) headers.Cookie = this.current.cookie;
    return fetch(this.origin + pathname, {
      headers, body, method:'POST', redirect:'error', signal:AbortSignal.timeout(12000)
    });
  }

  async refresh() {
    const response = await this.request('/api/account/device/refresh', '{}', this.current.device);
    if (response.status === 401) return this.forget();
    if (!response.ok) throw new Error('无法恢复账号，请稍后重试');
    const data = await response.json();
    if (data.username !== this.current.username) throw new Error('设备身份不匹配');
    this.current.cookie = this.cookie(response);
    this.nextRefresh = Date.now() + 12 * 3600000;
  }

  cookie(response) {
    const cookie = response.headers.get('set-cookie')?.split(';')[0];
    if (!/^arcane_session=[a-f0-9]{64}$/.test(cookie)) throw new Error('未收到有效会话');
    return cookie;
  }

  async login(pathname, body) {
    if (this.current) return Response.json({error:'请先退出当前账号'}, {status:409});
    const response = await this.request(pathname, body);
    const data = await response.json();
    if (!response.ok) return Response.json({error:data.error}, {status:response.status});
    const cookie = this.cookie(response);
    if (data.guest) {
      await this.save({username:data.username, cookie, origin:this.origin, expires:Date.now()+86400000});
    } else {
      if (!/^[a-f0-9]{64}$/.test(data.device_token)) throw new Error('服务端未启用设备登录');
      await this.save({username:data.username, device:data.device_token});
      this.current.cookie = cookie;
      this.nextRefresh = Date.now() + 12 * 3600000;
    }
    return Response.json({username:data.username,guest:data.guest});
  }

  async logout() {
    if (!this.current) return Response.json({});
    const device = this.current.device;
    const response = await this.request(device ? '/api/account/device/revoke' : '/api/account/logout', '{}', device);
    if (!response.ok && response.status !== 401) return Response.json({error:'退出失败，请重试'}, {status:503});
    this.forget();
    return Response.json({});
  }

  async api(req, url, retried=false) {
    const {pathname,search} = url;
    if (pathname.startsWith('/api/account/device/')) return new Response(null,{status:403});
    if (req.method === 'POST') {
      if (['/api/account/login','/api/account/register','/api/account/guest'].includes(pathname)) {
        return this.login(pathname,await req.text());
      }
      if (pathname === '/api/account/logout') return this.logout();
    }
    if (this.current?.device && Date.now() >= this.nextRefresh) await this.refresh();
    const headers = {Origin:this.origin};
    if (this.current?.cookie) headers.Cookie = this.current.cookie;
    if (req.headers.has('content-type')) headers['Content-Type'] = req.headers.get('content-type');
    const response = await fetch(this.origin + pathname + search, {
      method:req.method, headers, redirect:'error', signal:AbortSignal.timeout(20000),
      body:req.method === 'GET' ? undefined : await req.arrayBuffer()
    });
    if (pathname === '/api/account/me' && response.status === 401 && this.current) {
      if (this.current.device && !retried) {
        await this.refresh();
        if (this.current) return this.api(req, url,true);
      } else this.forget();
    }
    return new Response(response.body, {status:response.status,headers:{'Content-Type':response.headers.get('content-type') || 'application/json'}});
  }
}
module.exports = Account;
