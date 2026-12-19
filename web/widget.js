'use strict';
// The tile for the dashboard of the Proxmox Backup Server web interface: the case front with the LEDs, the fan, the temperatures and links
// into the page. It is shown in a frame, so a click on a link asks the web interface (postMessage) to open the page.
const U = window.UncUI;
const $ = (sel) => document.querySelector(sel);
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const glyph = (name) => `<span class="unc-glyph">${U.icon(name)}</span>`;
const LIMITS = { cpu: [70, 85], disk: [45, 55], nvme: [60, 70] };
const level = (v, kind) => (v == null ? 'na' : v >= LIMITS[kind][1] ? 'hot' : v >= LIMITS[kind][0] ? 'warm' : 'ok');
// The night mode counts only while the service dims the LEDs: switched on, inside the window and the LED control on.
const nightUntil = (s) => (s.led && s.led.enabled && s.led.night && s.config && s.config.led ? String(s.config.led.night.to).padStart(2, '0') + ':00' : null);
const hottest = (list) => list.reduce((m, v) => (v != null && (m == null || v > m) ? v : m), null);

function paintLeds(status) {
  const looks = status.led && status.led.enabled ? status.led.looks : null;
  const root = $('[data-front]');
  if (!looks || !root) return;
  const apply = (el, look) => {
    if (!el || !look) return;
    if (look === 'off') { el.style.background = '#3d444c'; el.style.boxShadow = 'none'; return; }
    const [color] = look.split(' ');
    el.style.background = color;
    el.style.boxShadow = `0 0 8px ${color}`;
  };
  apply(root.querySelector('.unc-pled.power'), looks.power);
  apply(root.querySelector('.unc-pled.lan'), looks.netdev);
  root.querySelectorAll('.unc-nbay .bar').forEach((bar, i) => apply(bar, looks['disk' + (i + 1)]));
}

// Six bays or more: every case is drawn as high as the DXP6800 Pro (312 px), so the eight-bay cases are wider, not flatter.
const FRONT_HEIGHT = 312;
function fitFront(front, bays) {
  front.style.maxWidth = '';
  if (bays < 6) return;
  // Parts of the drawing do not scale with its width, so a few steps get close.
  for (let i = 0; i < 4; i++) {
    const r = front.getBoundingClientRect();
    if (!r.width || !r.height || Math.abs(r.height - FRONT_HEIGHT) <= 1) return;
    front.style.maxWidth = Math.round(r.width * FRONT_HEIGHT / r.height) + 'px';
  }
}

function paint(s) {
  const front = $('[data-front]');
  const hw = s.hardware;
  const key = JSON.stringify(hw);
  const drawing = window.UncExtra.front(hw);
  front.hidden = !drawing;
  // Four bays or more (or a flat box without bays): the case gets a row of its own (wider with six or more), see widget.html.
  const n = hw ? hw.bays.length : 0;
  if (n >= 4 || (drawing && !n)) $('#w').dataset.many = n >= 6 ? 'wide' : 'mid'; else delete $('#w').dataset.many;
  if (!front.hidden && front.dataset.h !== key) { front.dataset.h = key; front.innerHTML = drawing; fitFront(front, n); }
  paintLeds(s);

  const mon = s.monitor && s.monitor.fans ? s.monitor.fans.filter((f) => f.confirmed && (f.rpm > 0 || f.header === 3)) : [];
  const fans = mon.length ? mon.map((f) => ({ id: 'w' + f.header, name: 'Gehäuselüfter ' + f.header, rpm: f.rpm, pct: f.duty_pct, auto: f.auto }))
    : (s.fans || []).map((f) => ({ id: 'w' + f.name, name: f.name, rpm: f.rpm, pct: f.pwm == null ? null : Math.round(f.pwm * 100 / 255), auto: null }));
  const box = $('[data-fans]');
  box.hidden = !fans.length;
  const fanHtml = fans.map((f) => `<div class="unc-fantile ${f.rpm > 0 ? '' : 'stopped'}">${U.fanIcon({ id: f.id, rpm: f.rpm }, U.icon('fan'))}
      <div class="unc-fantile-text"><strong>${esc(f.name)}</strong><span>${f.auto === true ? 'Automatik des Chips' : f.auto === false ? 'vom Dienst gesetzt' : ''}</span></div>
      <div class="unc-fantile-val"><b>${f.rpm > 0 ? f.rpm + ' <small>U/min</small>' : 'Steht still'}</b><span>${f.pct == null ? '' : f.pct + ' %'}</span></div>${U.meter(f.pct || 0)}</div>`).join('');
  if (box.dataset.h !== fanHtml) { box.dataset.h = fanHtml; box.innerHTML = fanHtml; }

  const disks = s.disks || [];
  const rows = [['CPU', s.cpu_c, 'cpu', 'chip']];
  const hdd = hottest(disks.filter((d) => d.hdd).map((d) => d.temp_c)), nvme = hottest(disks.filter((d) => !d.hdd).map((d) => d.temp_c));
  if (hdd != null) rows.push(['Platte', hdd, 'disk', 'drives']);
  if (nvme != null) rows.push(['NVMe', nvme, 'nvme', 'm2']);
  $('[data-temps]').innerHTML = rows.map(([l, v, kind, ico]) => `<span class="unc-stat is-stack is-lg"><small class="unc-muted">${glyph(ico)}${l}</small><b class="unc-t ${level(v, kind)}">${v == null ? '–' : deg(v)}</b></span>`).join('');

  const ssd = $('[data-nvme]');
  const chips = (hw && hw.nvme || []).filter((n) => n.temp != null).map((n) => `<span class="unc-stat" title="${esc(n.model)}"><small class="unc-muted">${glyph('m2')}${n.slot === 'm2' ? 'M.2' : 'M.2-' + n.slot.replace('m2-', '')}</small><b class="unc-t ${level(n.temp, 'nvme')}">${deg(n.temp)}</b></span>`).join('');
  ssd.hidden = !chips;
  if (ssd.dataset.h !== chips) { ssd.dataset.h = chips; ssd.innerHTML = chips; }

  const link = (nav, ico, text, sub) => `<a class="unc-pill" href="#" data-nav="${nav}"><span class="unc-ico">${U.icon(ico)}</span><span>${text}</span>${sub ? `<small>${sub}</small>` : ''}</a>`;
  $('[data-links]').innerHTML = [link('overview', 'home', 'Übersicht'), s.control ? link('fans', 'curve', 'Lüfter', s.control.active ? 'Dienst regelt' : 'Chip-Automatik') : '',
    hw && (hw.bays.length || drawing) ? link('case', 'box', 'Gehäuse') : '', s.led ? link('leds', 'bulb', 'LEDs', s.led.enabled ? 'Dienst steuert' : 'aus') : '', nightUntil(s) ? link('night', 'clock', 'Nachtmodus', 'bis ' + nightUntil(s)) : ''].join('');
  const alert = $('[data-alert]');
  alert.hidden = !(s.control && s.control.error);
  alert.textContent = s.control && s.control.error ? 'Lüftersteuerung: ' + s.control.error : '';
  state(s, fans, hdd, nvme);
  report();
}

// The header of the tile carries the essentials, so they stay visible: fan speeds and the hottest temperature.
let lastState = null;
function state(s, fans, hdd, nvme) {
  const parts = [];
  const rpm = fans.filter((f) => f.rpm > 0).map((f) => f.rpm);
  if (rpm.length) parts.push(rpm.join(' / ') + ' U/min');
  const top = [['CPU', s.cpu_c], ['Platte', hdd], ['NVMe', nvme]].filter(([, v]) => v != null).sort((a, b) => b[1] - a[1])[0];
  if (top) parts.push(top[0] + ' ' + deg(top[1]));
  if (nightUntil(s)) parts.push('Nachtmodus bis ' + nightUntil(s));
  const text = parts.length ? '· ' + parts.join(' · ') : '';
  if (text !== lastState) { lastState = text; parent.postMessage({ type: 'ugreen-nas-state', text }, '*'); }
}

// The web interface sizes the tile to its content.
let lastHeight = 0;
function report() {
  const h = Math.ceil(document.getElementById('w').getBoundingClientRect().height);
  if (h && h !== lastHeight) { lastHeight = h; parent.postMessage({ type: 'ugreen-nas-height', height: h }, '*'); }
}

async function poll() {
  try {
    const s = await (await fetch('api/status')).json();
    if (s.error) {
      $('[data-alert]').hidden = false;
      $('[data-alert]').textContent = s.error;
      report();
      return;
    }
    s.disks = s.disks || [];
    paint(s);
  } catch (e) { /* the next poll tries again */ }
}

document.addEventListener('click', (e) => {
  const a = e.target.closest('[data-nav]');
  if (!a) return;
  e.preventDefault();
  parent.postMessage({ type: 'ugreen-nas-open', view: a.dataset.nav }, '*');
});

// Same rule as the page: follow the system unless "light" or "dark" was chosen there (the page and the tile share the setting).
// The temperature unit chosen on the page (a single unit on the tile).
let unitF = false;
try { unitF = localStorage.getItem('ugreen-unit') === 'f'; } catch (e) { /* ignore */ }
const deg = (c) => Math.round(unitF ? c * 9 / 5 + 32 : c) + (unitF ? ' °F' : ' °C');
const lightMq = matchMedia('(prefers-color-scheme: light)');
function applyTheme() {
  let pref = 'auto';
  try { pref = localStorage.getItem('ugreen-theme') || 'auto'; } catch (e) { /* ignore */ }
  const theme = pref === 'light' || pref === 'dark' ? pref : (lightMq.matches ? 'light' : 'dark');
  $('#w').dataset.theme = theme;
  document.documentElement.style.background = theme === 'dark' ? '#262626' : 'transparent';
}
applyTheme();
lightMq.addEventListener('change', applyTheme);
poll();
setInterval(poll, 5000);
