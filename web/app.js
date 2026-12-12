'use strict';
const $ = (id) => document.getElementById(id);
const MODES = [['bios', 'BIOS'], ['quiet', 'Leise'], ['standard', 'Standard'], ['performance', 'Leistung'], ['full', 'Volle Drehzahl'], ['custom', 'Eigene Kurve']];
const PRESETS = {
  quiet: [[40, 20], [50, 30], [60, 55], [70, 100]], standard: [[40, 25], [50, 40], [60, 65], [70, 100]],
  performance: [[40, 35], [50, 55], [60, 80], [70, 100]], full: [[0, 100], [100, 100]],
};
const REASONS = {
  'CPU temperature unreadable': 'Notfall: CPU-Temperatur nicht lesbar, alle Lüfter 100 %',
  'CPU limit reached': 'Notfall: CPU-Grenze erreicht, alle Lüfter 100 %',
  'disk limit reached': 'Notfall: Platten-Grenze erreicht, alle Lüfter 100 %',
  'curve follows the CPU': 'Die Kurve folgt der CPU-Temperatur',
  'curve follows the hottest disk': 'Die Kurve folgt der heißesten Platte',
  'lowest fan speed held': 'Die niedrigste Drehzahl wird gehalten',
  'BIOS mode: the plugin does not regulate': 'BIOS-Modus: der Dienst regelt nicht',
};
let cfg = null, status = null, dirty = false;

function el(tag, attrs, text) {
  const e = document.createElement(tag);
  for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
  if (text !== undefined) e.textContent = text;
  return e;
}
const svg = (tag, attrs) => { const e = document.createElementNS('http://www.w3.org/2000/svg', tag); for (const k in attrs) e.setAttribute(k, attrs[k]); return e; };
const fmt = (v, unit) => (v == null ? '–' : Math.round(v) + ' ' + unit);

function curveOf(c) {
  if (c.mode === 'bios') return null;
  if (c.mode === 'custom') return c.points.map((p) => [p.temp, p.pct]);
  return PRESETS[c.mode];
}

function renderTiles(s) {
  const hot = s.disks.reduce((m, d) => (d.temp_c != null && (m == null || d.temp_c > m) ? d.temp_c : m), null);
  const live = s.monitor && s.monitor.fans ? s.monitor.fans.filter((f) => f.rpm > 100 && f.confirmed).sort((a, b) => b.rpm - a.rpm)[0] : null;
  const rpm = live ? live.rpm : (s.fans.length ? s.fans[0].rpm : null);
  const items = [['CPU', fmt(s.cpu_c, '°C')], ['Heißeste Platte', fmt(hot, '°C')],
    ['Ziel-Leistung', s.fan.target_pct == null ? 'BIOS' : fmt(s.fan.target_pct, '%')], ['Lüfter 1', fmt(rpm, 'U/min')]];
  const box = $('tiles');
  box.replaceChildren(...items.map(([l, v]) => { const t = el('div', { class: 'tile' }); t.append(el('div', { class: 'l' }, l), el('div', { class: 'v' }, v)); return t; }));
}

function renderChart(c, s) {
  const root = $('chart');
  root.replaceChildren();
  const X = (t) => 40 + (Math.min(Math.max(t, 30), 80) - 30) * 9.6, Y = (v) => 190 - v * 1.8;
  root.append(svg('rect', { x: 40, y: 10, width: 480, height: 180, class: 'bg' }));
  const pts = curveOf(c);
  if (pts) {
    const all = [[30, pts[0][1]], ...pts, [80, pts[pts.length - 1][1]]].map(([t, v]) => X(t) + ',' + Y(Math.max(v, c.min_pct)));
    root.append(svg('polyline', { points: all.join(' '), class: 'ln' }));
  }
  if (s.cpu_c != null) root.append(svg('line', { x1: X(s.cpu_c), x2: X(s.cpu_c), y1: 10, y2: 190, class: 'now' }));
  for (const [t, x] of [[30, 40], [50, 232], [70, 424]]) { const e = svg('text', { x, y: 208, class: 'mu' }); e.textContent = t + ' °C'; root.append(e); }
  $('why').textContent = REASONS[s.fan.reason] || s.fan.reason;
}

function renderForm() {
  $('modes').replaceChildren(...MODES.map(([k, l]) => {
    const b = el('button', { type: 'button', 'aria-pressed': String(cfg.mode === k) }, l);
    b.onclick = () => { cfg.mode = k; if (k === 'custom' && !cfg.points.length) cfg.points = PRESETS.standard.map(([temp, pct]) => ({ temp, pct })); dirty = true; draw(); };
    return b;
  }));
  const box = $('points');
  box.replaceChildren();
  if (cfg.mode === 'custom') {
    cfg.points.forEach((p, i) => {
      const o = el('output', {}, p.pct + ' %');
      const r = el('input', { type: 'range', min: 0, max: 100, value: p.pct, 'aria-label': 'Leistung bei ' + p.temp + ' Grad' });
      r.oninput = () => { p.pct = +r.value; o.textContent = p.pct + ' %'; dirty = true; renderChart(cfg, status); };
      const l = el('label'); l.append(el('span', {}, p.temp + ' °C'), r, o); box.append(l);
    });
  } else {
    box.append(el('p', { class: 'muted' }, 'Die Kurve dieses Modus ist fest. Für eigene Werte „Eigene Kurve“ wählen.'));
  }
  for (const [id, key, obj] of [['minpct', 'min_pct', cfg], ['limcpu', 'cpu', cfg.limits], ['limdisk', 'disk', cfg.limits]]) {
    const r = $(id), o = $(id + '-o');
    r.value = obj[key]; o.textContent = obj[key];
    r.oninput = () => { obj[key] = +r.value; o.textContent = r.value; dirty = true; };
  }
}

function renderTables(s) {
  $('disks').tBodies[0].replaceChildren(...s.disks.map((d) => {
    const tr = el('tr');
    const temp = d.standby ? 'Standby' : fmt(d.temp_c, '°C');
    tr.append(el('td', {}, '/dev/' + d.dev), el('td', {}, d.model), el('td', {}, d.size), el('td', {}, temp));
    return tr;
  }));
  $('fans').tBodies[0].replaceChildren(...s.fans.map((f) => {
    const tr = el('tr');
    tr.append(el('td', {}, f.chip), el('td', {}, f.name), el('td', {}, String(f.rpm)), el('td', {}, f.pwm == null ? '–' : String(f.pwm)));
    return tr;
  }));
  $('nofans').hidden = s.fans.length > 0;
  const l = s.leds, box = $('leds');
  box.replaceChildren(
    el('p', {}, 'i2c-dev: ' + (l.i2c_dev_module ? 'verfügbar (Modul oder im Kernel)' : 'nicht verfügbar (modprobe i2c-dev)')),
    el('p', {}, 'I2C-Busse: ' + (l.i2c_buses && l.i2c_buses.length ? l.i2c_buses.join(', ') : 'keine')),
    el('p', { class: 'muted' }, l.note));
  const pr = s.probe || {}, led = pr.led || {}, sio = pr.superio || {};
  const mon = sio.monitor;
  if (mon) {
    box.append(el('p', {}, 'Hardware-Monitor bei ' + (mon.base || '?') + (mon.error ? ' – ' + mon.error : '')));
    (mon.fans || []).forEach((f) => box.append(el('p', {}, 'Header ' + f.header + ': ' + f.rpm + ' U/min' +
      (f.duty_pct != null ? ', Leistung ' + f.duty_pct + ' %' + (f.auto ? ' (automatisch)' : ' (manuell)') : '') +
      (f.confirmed ? '' : ' – im Unraid-Projekt unbestätigt'))));
  }
  box.append(
    el('p', {}, 'Controller bei ' + (led.addr || '0x3a') + (led.bus ? ' auf ' + led.bus : '') + ': ' +
      (led.chip_id ? 'Kennung ' + led.chip_id + (led.match ? ' – passt zum bekannten LED-Controller' : ' – unbekannt') : 'nicht gelesen' + (led.error ? ' (' + led.error + ')' : ''))),
    el('p', {}, 'Super-I/O: ' + (!sio.checked ? 'nicht geprüft (Dienst mit -probe-superio starten)'
      : sio.chip_id ? sio.chip_id + (sio.chip ? ' (' + sio.chip + ')' : '') + ' an Port ' + sio.port : 'nicht gelesen' + (sio.error ? ' (' + sio.error + ')' : ''))));
}

function renderMonitor(s) {
  const m = s.monitor, panel = $('monitor-panel');
  panel.hidden = !m;
  if (!m) return;
  $('monitor').tBodies[0].replaceChildren(...(m.fans || []).map((f) => {
    const tr = el('tr');
    tr.append(el('td', {}, String(f.header)), el('td', {}, f.rpm ? String(f.rpm) : '–'),
      el('td', {}, f.duty_pct == null ? '–' : f.duty_pct + ' %'),
      el('td', {}, f.auto == null ? '–' : (f.auto ? 'automatisch' : 'manuell')),
      el('td', {}, (f.note === 'no PWM output known' ? 'kein PWM-Ausgang bekannt' : f.note) || (f.confirmed ? (f.rpm ? 'Lüfter dreht' : 'kein Lüfter erkannt') : 'im Unraid-Projekt unbestätigt')));
    return tr;
  }));
  $('monitor-temps').textContent = m.error ? m.error : 'Temperatureingänge des Chips: ' + (m.temps || []).map((t) => (t == null ? '–' : t + ' °C')).join(', ');
}

function renderControl(s) {
  const c = s.control, box = $('ctl');
  box.hidden = !c;
  if (!c) return;
  const on = $('ctl-on');
  on.checked = !!s.config.control;
  box.classList.toggle('on', c.enabled);
  const t = c.error ? 'Fehler: ' + c.error
    : c.stalled ? 'Lüfter steht: der Chip regelt wieder selbst'
    : c.active ? 'regelt: Ziel ' + c.target_pct + ' %, eingestellt ' + c.applied_pct + ' %'
    : c.enabled ? 'an, wartet (Modus BIOS gibt die Lüfter an den Chip zurück)' : 'aus: die Automatik des Chips regelt';
  $('ctl-state').textContent = t;
}

$('ctl-on').onchange = async (ev) => {
  const want = ev.target.checked;
  if (want && !confirm('Der Dienst schreibt dann alle 2 Sekunden in den Lüfterchip und gibt die Werte beim Beenden an den Chip zurück. Einschalten?')) { ev.target.checked = false; return; }
  const body = Object.assign({}, status.config, { control: want });
  const r = await fetch('api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const j = await r.json();
  if (!r.ok) { ev.target.checked = !want; $('ctl-state').textContent = j.error; return; }
  if (cfg) cfg.control = want;
};

const LED_NAMES = [['power', 'Power'], ['netdev', 'Netzwerk'], ['disk1', 'Schacht 1'], ['disk2', 'Schacht 2']];
const EFFECTS = [['static', 'Statisch'], ['breath', 'Atmen'], ['blink', 'Blinken'], ['off', 'Aus']];

let ledBuilt = false;
function renderLED(s, force) {
  const st = s.led, panel = $('led-panel');
  panel.hidden = !st;
  if (!st || !cfg) return;
  const l = cfg.led;
  $('led-on').checked = !!s.config.led.enabled;
  $('led-ctl').classList.toggle('on', st.enabled);
  $('led-state').textContent = st.error ? 'Fehler: ' + st.error : st.enabled ? (st.night ? 'an, Nachtmodus aktiv' : 'an') : 'aus: die LEDs behalten ihren letzten Zustand';
  $('led-looks').replaceChildren(...LED_NAMES.map(([k, n]) => {
    const look = (st.looks && st.looks[k]) || '–';
    const d = el('div', { class: 'look' }), dot = el('i');
    dot.style.background = look.startsWith('#') ? look.split(' ')[0] : 'transparent';
    d.append(dot, el('small', {}, n + ' · ' + look));
    return d;
  }));
  // do not rebuild the form while a field of it is being edited, unless a button asks for it
  if (!force && ledBuilt && $('led-form').contains(document.activeElement)) return;
  ledBuilt = true;
  $('led-modes').replaceChildren(...[['status', 'Status'], ['manual', 'Manuell']].map(([k, n]) => {
    const b = el('button', { type: 'button', 'aria-pressed': String(l.mode === k) }, n);
    b.onclick = () => { l.mode = k; dirty = true; renderLED(status, true); };
    return b;
  }));
  $('led-bright').value = l.brightness; $('led-bright-o').textContent = l.brightness;
  $('led-bright').oninput = (e) => { l.brightness = +e.target.value; $('led-bright-o').textContent = l.brightness; dirty = true; };
  const box = $('led-manual');
  box.replaceChildren();
  if (l.mode === 'manual') {
    LED_NAMES.forEach(([k, n]) => {
      const m = l.manual[k] || (l.manual[k] = { color: '#ffffff', effect: 'static' });
      const color = el('input', { type: 'color', value: m.color, 'aria-label': 'Farbe ' + n });
      color.oninput = () => { m.color = color.value; dirty = true; };
      const row = el('div', { class: 'manual-row' });
      row.append(el('b', {}, n), color);
      EFFECTS.forEach(([e, name]) => {
        const b = el('button', { type: 'button', 'aria-pressed': String(m.effect === e) }, name);
        b.onclick = () => { m.effect = e; dirty = true; renderLED(status, true); };
        row.append(b);
      });
      box.append(row);
    });
  } else {
    box.append(el('p', { class: 'muted' }, 'Status: Power weiß, Netzwerk blau (Link) oder rot, Schächte grün, gelb ab 45 °C, rot ab der Platten-Grenze, gedimmt im Standby, aus ohne Platte. Die Schachtzuordnung folgt der Reihenfolge der SATA-Anschlüsse und ist noch nicht auf dem Gerät bestätigt.'));
  }
  $('night-on').checked = l.night.enabled; $('night-from').value = l.night.from; $('night-to').value = l.night.to; $('night-b').value = l.night.brightness;
  $('night-on').onchange = (e) => { l.night.enabled = e.target.checked; dirty = true; };
  $('night-from').oninput = (e) => { l.night.from = +e.target.value; dirty = true; };
  $('night-to').oninput = (e) => { l.night.to = +e.target.value; dirty = true; };
  $('night-b').oninput = (e) => { l.night.brightness = +e.target.value; dirty = true; };
}

async function postConfig(body) {
  const r = await fetch('api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  return { ok: r.ok, body: await r.json() };
}

$('led-on').onchange = async (ev) => {
  const want = ev.target.checked;
  if (want && !confirm('Der Dienst schreibt dann die LED-Farben in den LED-Controller. Beim Ausschalten behalten die LEDs ihren letzten Zustand. Einschalten?')) { ev.target.checked = false; return; }
  const body = Object.assign({}, status.config, { led: Object.assign({}, cfg.led, { enabled: want }) });
  const r = await postConfig(body);
  if (!r.ok) { ev.target.checked = !want; $('led-state').textContent = r.body.error; return; }
  cfg.led.enabled = want;
};

$('led-form').onsubmit = async (ev) => {
  ev.preventDefault();
  const r = await postConfig(cfg);
  $('led-msg').textContent = r.ok ? 'Gespeichert' : r.body.error;
  $('led-msg').className = r.ok ? '' : 'bad';
  if (r.ok) { cfg = r.body; dirty = false; renderLED(status, true); }
};

function draw() { renderForm(); renderChart(cfg, status); }

async function poll() {
  try {
    const s = await (await fetch('api/status')).json();
    if (s.error) { $('why').textContent = s.error; $('model').textContent = ''; return; }
    s.disks = s.disks || []; s.fans = s.fans || []; s.leds.i2c_buses = s.leds.i2c_buses || [];
    status = s;
    $('model').textContent = s.model || 'Modell unbekannt';
    $('demo').hidden = !s.demo;
    if (!cfg || !dirty) { cfg = s.config; renderForm(); }
    renderTiles(s); renderTables(s); renderMonitor(s); renderControl(s); renderLED(s);
    renderChart(cfg, s);
  } catch (e) { $('why').textContent = 'Keine Verbindung zum Dienst'; }
}

$('form').onsubmit = async (ev) => {
  ev.preventDefault();
  const r = await fetch('api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(cfg) });
  const body = await r.json();
  $('msg').textContent = r.ok ? 'Gespeichert' : body.error;
  $('msg').className = r.ok ? '' : 'bad';
  if (r.ok) { cfg = body; dirty = false; draw(); }
};
$('theme').onclick = () => { const dk = document.documentElement.classList.toggle('dk'); $('theme').textContent = dk ? 'Hell' : 'Dunkel'; };
if (matchMedia('(prefers-color-scheme: dark)').matches) $('theme').click();
poll(); setInterval(poll, 2000);
