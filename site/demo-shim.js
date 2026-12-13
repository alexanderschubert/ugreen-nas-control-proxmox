// The service page without a service: answers the page's api/ calls from the files next to it (made by scripts/build-site.sh from the
// demo mode of the service) and keeps what the visitor changes in memory only. Nothing is sent anywhere.
// ?product=pbs|pve picks the Proxmox product the page shows (default pbs).
(function () {
  'use strict';
  var params = new URLSearchParams(location.search);
  var product = params.get('product') === 'pve' ? 'pve' : 'pbs';
  var realFetch = window.fetch.bind(window);
  var files = {};
  var started = Date.now();
  var cfg = null, upd = null, timers = [];
  // The page reloads once after an update; what the visitor changed survives that (and only that: the tab's session).
  var KEY = 'unc-demo-' + product;
  try { var kept = JSON.parse(sessionStorage.getItem(KEY) || '{}'); cfg = kept.cfg || null; upd = kept.upd || null; } catch (e) {}
  function keep() { try { sessionStorage.setItem(KEY, JSON.stringify({ cfg: cfg, upd: upd })); } catch (e) {} }
  if (upd && upd.busy) { upd.busy = ''; upd.done = 0; upd.total = 0; upd.target = ''; }

  function load(name) {
    if (!files[name]) files[name] = realFetch('api/' + name + '.json').then(function (r) { return r.json(); });
    return files[name];
  }
  function clone(v) { return JSON.parse(JSON.stringify(v)); }
  function reply(body, code) {
    return new Response(JSON.stringify(body), { status: code || 200, headers: { 'Content-Type': 'application/json' } });
  }
  function swap(s) { return typeof s === 'string' ? s.replace(/pbs/g, product) : s; }
  function wave(base, amp, period) { return base + amp * Math.sin((Date.now() - started) / 1000 / period); }

  function status() {
    return Promise.all([load('status'), state()]).then(function (r) {
      var s = clone(r[0]);
      s.time = new Date().toISOString();
      s.platform = product;
      s.version = upd.version;
      if (s.cpu_c != null) s.cpu_c = Math.round(wave(52, 8, 20));
      (s.fans || []).forEach(function (f) { f.rpm = Math.round(wave(1180, 80, 15)); });
      if (s.info) {
        s.info.product_version = product === 'pve' ? '9.1.2' : '4.2.15';
        s.info.uptime_s = (s.info.uptime_s || 0) + Math.round((Date.now() - started) / 1000);
      }
      return s;
    });
  }

  // The recorded history ends at the time it was recorded; move it so that it ends now.
  function history(range) {
    return load(range === '24h' ? 'history-24h' : 'history').then(function (h) {
      h = clone(h);
      var shift = Math.floor(Date.now() / 1000) - h.now;
      h.since += shift; h.now += shift;
      (h.samples || []).forEach(function (p) { p.t += shift; });
      return h;
    });
  }

  function state() {
    return load('update').then(function (u) {
      if (!upd) {
        upd = clone(u);
        upd.flavor = product;
        ['stable', 'next'].forEach(function (k) { if (upd[k]) { upd[k].tag = swap(upd[k].tag); upd[k].name = swap(upd[k].name); } });
        upd.checked_at = Math.floor(Date.now() / 1000);
        recompute();
      }
      return upd;
    });
  }
  function recompute() {
    var rel = upd.channel === 'next' ? upd.next : upd.stable;
    upd.update_available = !!rel && rel.version !== upd.version && upd.version < rel.version;
  }
  // A made-up installation: download, check, install, restart, then the new version.
  function install(channel) {
    var rel = channel === 'next' ? upd.next : upd.stable;
    var steps = ['verifying', 'installing', 'restarting'];
    upd.busy = 'downloading'; upd.done = 0; upd.total = rel.size; upd.target = rel.version; upd.channel = channel;
    for (var i = 1; i <= 8; i++) (function (n) { timers.push(setTimeout(function () { upd.done = Math.round(rel.size * n / 8); }, 400 * n)); })(i);
    steps.forEach(function (s, j) { timers.push(setTimeout(function () { upd.busy = s; }, 3200 + 1200 * j)); });
    timers.push(setTimeout(function () {
      upd.busy = ''; upd.done = 0; upd.total = 0; upd.version = rel.version; upd.target = ''; recompute(); keep();
    }, 3200 + 1200 * steps.length));
  }

  function route(method, path, body) {
    var q = path.split('?'), name = q[0].replace(/^\/?api\//, '');
    if (method === 'GET') {
      if (name === 'status') return status().then(reply);
      if (name === 'config') return (cfg ? Promise.resolve(cfg) : load('config').then(function (c) { cfg = clone(c); return cfg; })).then(function (c) { return reply(c); });
      if (name === 'history') return history(new URLSearchParams(q[1] || '').get('range')).then(reply);
      if (name === 'update') return state().then(function (u) { return reply(u); });
    } else {
      if (name === 'config') { cfg = body; keep(); return Promise.resolve(reply(cfg)); }
      if (name === 'led/identify' || name === 'led/shutdown-test' || name === 'notify/test') return Promise.resolve(reply({ ok: true }));
      if (name === 'update') {
        return state().then(function () {
          if (body.action === 'switch' && !upd.busy) install(body.channel);
          else if (body.action === 'check') upd.checked_at = Math.floor(Date.now() / 1000);
          return reply(upd);
        });
      }
    }
    return Promise.resolve(reply({ error: 'nicht Teil der Demo' }, 404));
  }

  window.fetch = function (input, init) {
    var url = typeof input === 'string' ? input : input.url;
    var path = url.replace(location.origin, '').replace(/^\.?\//, '');
    if (!/^api\//.test(path)) return realFetch(input, init);
    var method = ((init && init.method) || 'GET').toUpperCase();
    var body = null;
    if (init && init.body) { try { body = JSON.parse(init.body); } catch (e) { body = {}; } }
    return route(method, path, body);
  };
})();
