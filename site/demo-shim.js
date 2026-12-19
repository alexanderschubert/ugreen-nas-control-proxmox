// The service page without a service: answers the page's api/ calls from the files next to it (made by scripts/build-site.sh from the
// demo mode of the service) and keeps what the visitor changes in memory only. Nothing is sent anywhere.
// ?product=pbs|pve picks the Proxmox product the page shows (default pbs), ?model=<id> the UGREEN model (default dxp2800); the page can
// change both itself (api/demo/model), like the demo mode of the service does.
(function () {
  'use strict';
  var params = new URLSearchParams(location.search);
  var realFetch = window.fetch.bind(window);
  var files = {};
  var started = Date.now();
  var product = 'pbs', model = 'dxp2800', scenario = '';
  var cfg = null, upd = null, timers = [];
  // The page reloads once after an update, and a visitor reloads the page: what was chosen and changed survives that (and only that:
  // the tab's session).
  var KEY = 'unc-demo';
  try {
    var kept = JSON.parse(sessionStorage.getItem(KEY) || '{}');
    cfg = kept.cfg || null; upd = kept.upd || null; product = kept.product || product; model = kept.model || model; scenario = kept.scenario || '';
  } catch (e) {}
  if (params.get('product') === 'pve' || params.get('product') === 'pbs') product = params.get('product');
  if (params.get('model')) model = params.get('model');
  // The address says where to start; a reload then keeps what the visitor chose since.
  if (params.has('product') || params.has('model')) {
    params.delete('product'); params.delete('model');
    try { window.history.replaceState(null, '', location.pathname + (params.toString() ? '?' + params : '') + location.hash); } catch (e) {}
  }
  function keep() { try { sessionStorage.setItem(KEY, JSON.stringify({ cfg: cfg, upd: upd, product: product, model: model, scenario: scenario })); } catch (e) {} }
  if (upd && upd.busy) { upd.busy = ''; upd.done = 0; upd.total = 0; upd.target = ''; }

  function load(name) {
    if (!files[name]) files[name] = realFetch('api/' + name + '.json').then(function (r) { return r.json(); });
    return files[name];
  }
  function clone(v) { return JSON.parse(JSON.stringify(v)); }
  function reply(body, code) {
    return new Response(JSON.stringify(body), { status: code || 200, headers: { 'Content-Type': 'application/json' } });
  }
  function swap(s) { return typeof s === 'string' ? s.replace(/pbs|pve/g, product) : s; }
  function wave(base, amp, period) { return base + amp * Math.sin((Date.now() - started) / 1000 / period); }

  function currentConfig() {
    return cfg ? Promise.resolve(cfg) : load('config').then(function (c) { cfg = clone(c); return cfg; });
  }

  function current() {
    return load('demo-models').then(function (all) {
      return all.find(function (m) { return m.id === model; }) || all.find(function (m) { return m.id === 'dxp2800'; });
    });
  }

  // The sample hardware of the model with the details the pages show, as internal/server/demo.go does.
  function hardware(m) {
    var hw = clone(m.hardware);
    hw.cpu = m.cpu || '';
    hw.cpu_chip = 'coretemp'; hw.board_c = 29; hw.gpu_c = 51; hw.gpu_chip = 'i915';
    hw.bays = hw.bays || []; hw.net = hw.net || []; hw.nvme = hw.nvme || []; hw.memory = hw.memory || [];
    hw.bays.forEach(function (b) {
      if (b.present) { b.ata_port = b.bay; b.serial = 'ZW6' + (24 + b.bay) + 'X9Y'; }
    });
    hw.net.forEach(function (p) {
      if (p.link) { p.temp_c = 67; p.temps = [{ label: 'PHY', c: 67 }, { label: 'MAC', c: 66 }]; }
    });
    hw.nvme.forEach(function (n) {
      if (n.temp != null) n.readings = [{ label: 'Composite', c: n.temp }];
    });
    return hw;
  }

  // What the scenarios put on the LEDs; the names are those of internal/server/demomodels.go.
  var SCENARIOS = [
    { id: '', name: 'Alles in Ordnung' }, { id: 'scrub', name: 'ZFS: Scrub läuft' }, { id: 'resilver', name: 'ZFS: Resilver läuft' },
    { id: 'fault', name: 'ZFS: Platte ausgefallen' }, { id: 'smartwarn', name: 'SMART: Warnung' }, { id: 'smartfail', name: 'SMART: Fehler' },
    { id: 'jobrun', name: 'Backup läuft' }, { id: 'jobfail', name: 'Backup fehlgeschlagen' }
  ];
  function own(manual, name, fallback) {
    var c = manual && manual[name] && manual[name].color;
    return /^#[0-9a-fA-F]{6}$/.test(c || '') ? c.toLowerCase() : fallback;
  }
  // The looks of the LEDs like internal/led (statusLook), for the settings of the page and the scenario.
  function ledLooks(m, hw, c) {
    var L = (c && c.led) || {}, manual = L.manual || {}, on = L.states || { zfs: true, smart: true, jobs: true };
    var hot = ((c && c.limits) || {}).disk || 55, out = {}, n = 0; // n counts the present bays seen so far
    var fx = function (n, color, effect) { var e = manual[n] && manual[n].effect; return color + ' ' + (effect || e || 'static'); };
    if (L.mode === 'manual') {
      ['power', 'netdev'].concat(hw.bays.filter(function (b) { return b.present; }).map(function (b) { return 'disk' + b.bay; })).forEach(function (n) {
        out[n] = manual[n] ? manual[n].color + ' ' + (manual[n].effect || 'static') : '#ffffff static';
      });
      return out;
    }
    var power = own(manual, 'power', '#ffffff'), pe = manual.power && ['breath', 'blink', 'off'].indexOf(manual.power.effect) >= 0 ? manual.power.effect : 'static';
    out.power = power + ' ' + pe;
    if (on.jobs && scenario === 'jobrun') out.power = power + ' breath';
    if (on.jobs && scenario === 'jobfail') out.power = '#d9352b blink';
    out.netdev = own(manual, 'netdev', '#2f7fd1') + ' static';
    if (m.led === 'power') return out;
    hw.bays.forEach(function (b) {
      if (!b.present) return;
      var name = 'disk' + b.bay, zfs = '', smart = '';
      if (scenario === 'scrub') zfs = 'scrub';
      if (scenario === 'resilver' && n === 0) zfs = 'resilver';
      if (scenario === 'fault' && n === 1) zfs = 'fault';
      if (scenario === 'smartwarn' && n === 0) smart = 'warn';
      if (scenario === 'smartfail' && n === 0) smart = 'fail';
      n++;
      var ok = own(manual, name, '#2e9d4f');
      if ((on.smart && smart === 'fail') || (on.zfs && zfs === 'fault')) out[name] = '#d9352b blink';
      else if (b.temp != null && b.temp >= hot) out[name] = '#d9352b static';
      else if (on.smart && smart === 'warn') out[name] = '#e0a000 breath';
      else if (on.zfs && zfs === 'resilver') out[name] = '#ff8c00 breath';
      else if (on.zfs && zfs === 'scrub') out[name] = '#00c8c8 breath';
      else if (b.standby) out[name] = ok + ' static';
      else if (b.temp != null && b.temp >= 45) out[name] = '#e0a000 static';
      else out[name] = ok + ' static';
    });
    return out;
  }

  function quietActive(q, t) {
    var mins = function (x) { var m = /^(\d\d):(\d\d)$/.exec(x || ''); return m ? (+m[1]) * 60 + (+m[2]) : -1; };
    var from = mins(q.from), to = mins(q.to);
    if (!q.enabled || from < 0 || to < 0 || from === to) return false;
    var day = (t.getDay() + 6) % 7, m = t.getHours() * 60 + t.getMinutes();
    var on = function (d) { return !q.days || q.days.length !== 7 || q.days[d]; };
    if (from < to) return on(day) && m >= from && m < to;
    if (m >= from) return on(day);
    return m < to && on((day + 6) % 7);
  }

  function status() {
    return Promise.all([load('status'), state(), current(), currentConfig()]).then(function (r) {
      var s = clone(r[0]), m = r[2];
      s.time = new Date().toISOString();
      s.platform = product;
      s.version = upd.version;
      s.model = m.dmi;
      s.hardware = hardware(m);
      s.disks = s.hardware.bays.filter(function (b) { return b.present; }).map(function (b) {
        return { dev: b.device, model: b.model, serial: b.serial, size: (b.size_bytes / Math.pow(2, 40)).toFixed(1) + 'T', size_bytes: b.size_bytes, hdd: b.hdd, temp_c: b.temp, standby: b.standby };
      });
      // The LEDs of the model: one per present bay, the power LED and the network LED; none on a model without LED control.
      if (m.led === 'none') s.led = null;
      else if (s.led) s.led.looks = ledLooks(m, s.hardware, r[3]);
      // The quiet window, as the controller reports it.
      if (s.control && r[3].quiet && quietActive(r[3].quiet, new Date())) { s.control.quiet = true; s.control.quiet_pct = r[3].quiet.pct; }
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
        ['stable', 'next'].forEach(function (k) { if (upd[k]) { upd[k].name = swap(upd[k].name); if (upd[k].tag !== 'next-channel') upd[k].tag = swap(upd[k].tag); } });
        upd.checked_at = Math.floor(Date.now() / 1000);
        recompute();
      }
      upd.flavor = product;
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

  function choices() {
    return load('demo-models').then(function (all) {
      return {
        models: all.map(function (m) { return { id: m.id, name: m.name, series: m.series, status: m.status }; }),
        model: model, platform: product, scenarios: SCENARIOS, scenario: scenario
      };
    });
  }

  function route(method, path, body) {
    var q = path.split('?'), name = q[0].replace(/^\/?api\//, '');
    if (method === 'GET') {
      if (name === 'status') return status().then(function (s) { return reply(s); });
      if (name === 'config') return currentConfig().then(function (c) { return reply(c); });
      if (name === 'history') return history(new URLSearchParams(q[1] || '').get('range')).then(function (h) { return reply(h); });
      if (name === 'update') return state().then(function (u) { return reply(u); });
      if (name === 'demo/models') return choices().then(function (c) { return reply(c); });
    } else {
      if (name === 'config') { cfg = body; keep(); return Promise.resolve(reply(cfg)); }
      if (name === 'fan-profile/check') {
        return Promise.resolve(body && body.schema === 1 && body.kind === 'ugreen-nas-control-proxmox-fan-profile' ? reply({ ok: true }) : reply({ error: 'not a fan profile of this service (kind)' }, 400));
      }
      if (name === 'mqtt/test') return Promise.resolve(reply({ error: 'In der Demo gibt es keinen Broker zum Testen.' }, 400));
      if (name === 'led/identify' || name === 'led/shutdown-test' || name === 'notify/test') return Promise.resolve(reply({ ok: true }));
      if (name === 'demo/model') {
        return load('demo-models').then(function (all) {
          if (body.model && !all.some(function (m) { return m.id === body.model; })) return reply({ error: 'unknown model "' + body.model + '"' }, 400);
          if (body.platform && body.platform !== 'pbs' && body.platform !== 'pve') return reply({ error: 'product must be pbs or pve' }, 400);
          if (body.scenario != null && !SCENARIOS.some(function (x) { return x.id === body.scenario; })) return reply({ error: 'unknown scenario "' + body.scenario + '"' }, 400);
          if (body.model) model = body.model;
          if (body.scenario != null) scenario = body.scenario;
          if (body.platform && body.platform !== product) { product = body.platform; upd = null; }
          keep();
          return choices().then(function (c) { return reply(c); });
        });
      }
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
