'use strict';
// The page. Markup and styles come from the Unraid plugin (vendor/): cards, switches, buttons, pills and the drawings of the case.
const U = window.UncUI;
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const ico = (name) => `<span class="unc-ico">${U.icon(name)}</span>`;

const VIEWS = [
  ['Cockpit', [['overview', 'Übersicht', 'home', 'Gehäuse, Kühlung und Temperaturen auf einen Blick.'], ['case', 'Gehäuse', 'box', 'Die Laufwerke im Einzelnen, die Rückseite und der Innenraum.'], ['sensors', 'Sensoren', 'thermo', 'Temperaturen, Platten und der Lüfterchip.']]],
  ['Lüfter', [['fans', 'Lüfter', 'curve', 'Modus, Kurve und die Lüftersteuerung dieses Dienstes.']]],
  ['LEDs', [['leds', 'LEDs', 'bulb', 'Farben, Effekte, Laufwerksstatus und Nachtmodus der Front-LEDs.']]],
  ['System', [['about', 'Über', 'info', 'Was der Dienst erkannt hat.']]],
];
const MODES = [['bios', 'BIOS', 'bios', 'Feste Werte, keine Regelung'], ['quiet', 'Leise', 'leaf', 'Zurückhaltend, ab 20 %'], ['standard', 'Standard', 'gauge', 'Ausgewogen, ab 25 %'],
  ['performance', 'Leistung', 'flame', 'Kühler, lauter, ab 35 %'], ['full', 'Volle Drehzahl', 'max', 'Immer 100 %'], ['custom', 'Eigene Kurve', 'pen', 'Deine eigenen Kurven']];
const PRESETS = { quiet: [[40, 20], [50, 30], [60, 55], [70, 100]], standard: [[40, 25], [50, 40], [60, 65], [70, 100]], performance: [[40, 35], [50, 55], [60, 80], [70, 100]], full: [[0, 100], [100, 100]] };
const LEDS = [['power', 'Power'], ['netdev', 'Netzwerk'], ['disk1', 'Schacht 1'], ['disk2', 'Schacht 2']];
const EFFECTS = [['static', 'Statisch'], ['breath', 'Atmen'], ['blink', 'Blinken'], ['off', 'Aus']];
// Models whose rear and inside drawings are known.
const PLATFORMS = { pbs: ['PBS', 'Proxmox Backup Server', 'PBS'], pve: ['PVE', 'Proxmox Virtual Environment', 'PVE'], proxmox: ['Proxmox', 'Proxmox VE und Backup Server', 'PX'] };
const DRAWINGS = { DXP2800: { rear: (hw) => U.rear2800Html(hw, 'LAN 2.5G'), inside: (hw) => U.inside2800gtHtml(hw) } };

let status = null, cfg = null, view = 'overview';
const dirty = { fan: false, led: false };
const built = {};

const fmt = (v, unit) => (v == null ? '–' : Math.round(v) + ' ' + unit);
const range = (id, min, max, value, unit) => U.rangeField({ id, min, max, value, unit });
const fill = (el) => el.style.setProperty('--fill', ((el.value - el.min) / (el.max - el.min)) * 100 + '%');
const card = (title, ico, body) => `<article class="unc-card">${U.cardHead(title, { ico })}${body}</article>`;

// The page icon is the logo with the same badge on its corner.
let logoSvg = null, faviconTag = null;
async function setFavicon(tag) {
  if (faviconTag === tag) return;
  faviconTag = tag;
  try {
    if (!logoSvg) logoSvg = await (await fetch('logo.svg')).text();
    const badge = tag ? `<rect x="16" y="43" width="48" height="19" rx="9.5" fill="#2f7cf6" stroke="#10151b" stroke-width="2"/><text x="40" y="57" text-anchor="middle" font-family="Arial,Helvetica,sans-serif" font-weight="700" font-size="13" fill="#fff">${tag}</text>` : '';
    const svg = logoSvg.replace('</svg>', badge + '</svg>');
    document.querySelector('link[rel=icon]').href = 'data:image/svg+xml,' + encodeURIComponent(svg);
  } catch (e) { /* the plain icon stays */ }
}

// ---------- shell ----------
function buildNav() {
  $('nav').innerHTML = VIEWS.map(([group, items]) => `<div class="unc-nav-group">${group}</div>` +
    items.map(([id, title, i]) => `<button type="button" data-nav="${id}">${ico(i)}<span>${title}</span></button>`).join('')).join('');
  $('nav').onclick = (e) => { const b = e.target.closest('[data-nav]'); if (b) show(b.dataset.nav); };
}

function show(id) {
  view = id;
  history.replaceState(null, '', '#' + id);
  document.querySelectorAll('.unc-nav button').forEach((b) => b.classList.toggle('active', b.dataset.nav === id));
  document.querySelectorAll('.unc-view').forEach((v) => v.classList.toggle('active', v.dataset.view === id));
  const meta = VIEWS.flatMap(([, items]) => items).find((x) => x[0] === id);
  $('title').textContent = meta[1];
  $('subtitle').textContent = meta[3];
}

// The look follows the system (light or dark) as long as nobody chose one; the button cycles Auto, Hell, Dunkel and remembers the choice.
const lightMq = matchMedia('(prefers-color-scheme: light)');
let themePref = 'auto';
try { themePref = localStorage.getItem('ugreen-theme') || 'auto'; } catch (e) { /* private mode */ }
if (!['auto', 'light', 'dark'].includes(themePref)) themePref = 'auto';
function applyTheme() {
  const t = themePref === 'auto' ? (lightMq.matches ? 'light' : 'dark') : themePref;
  $('unc').dataset.theme = t;
  $('theme').textContent = { auto: 'Auto', light: 'Hell', dark: 'Dunkel' }[themePref];
  $('theme').title = 'Darstellung: ' + { auto: 'wie das System', light: 'immer hell', dark: 'immer dunkel' }[themePref];
}

// ---------- views ----------
function buildViews() {
  $('views').innerHTML = [
    `<section class="unc-view" data-view="overview"><div class="unc-ov">
       <article class="unc-card unc-ov-case">${U.cardHead('Gehäuse', { ico: 'box' })}<div class="unc-hero" id="hero"></div><div class="unc-ov-foot" id="ovfoot"></div></article>
       <article class="unc-card unc-ov-cool">${U.cardHead('Kühlung', { ico: 'fan' })}<div class="unc-fantiles" id="fantiles"></div><p class="unc-muted" id="fanhint"></p></article>
       <article class="unc-card unc-ov-compute">${U.cardHead('Temperaturen', { ico: 'chip' })}<div id="compute"></div></article>
       <article class="unc-card unc-ov-net">${U.cardHead('Netzwerk', { ico: 'net' })}<div id="netinfo"></div></article>
     </div></section>`,
    `<section class="unc-view" data-view="case">
       ${card('Laufwerke', 'drives', '<div id="drives"></div>')}
       ${card('Rückseite', 'rear', '<div class="unc-stage" id="rear"></div>')}
       ${card('Innenraum', 'board', '<div class="unc-stage board-svg" id="inside"></div><p class="unc-note" id="insidenote"></p>')}
     </section>`,
    `<section class="unc-view" data-view="sensors">
       ${card('Laufwerke', 'drives', '<div class="unc-table-wrap"><table class="unc-table" id="t-disks"><thead><tr><th>Gerät</th><th>Modell</th><th>Größe</th><th>Temperatur</th></tr></thead><tbody></tbody></table></div>')}
       ${card('Lüfterchip IT8613E', 'fan', '<div class="unc-table-wrap"><table class="unc-table" id="t-mon"><thead><tr><th>Anschluss</th><th>U/min</th><th>Leistung</th><th>Modus</th><th>Hinweis</th></tr></thead><tbody></tbody></table></div><p class="unc-muted" id="mon-note"></p>')}
       ${card('Temperaturen', 'thermo', '<div id="t-temps"></div>')}
     </section>`,
    `<section class="unc-view" data-view="fans">
       <article class="unc-card">${U.cardHead('Lüftersteuerung', { ico: 'gear' })}
         ${U.switchRow({ id: 'ctl-on', title: 'Lüftersteuerung dieses Dienstes einschalten', hint: '', hintId: 'ctl-state' })}
         <p class="unc-note" id="ctl-na" hidden>Für dieses Gerät gibt es keine Lüftersteuerung. Sie setzt eine bestätigte Verdrahtung voraus.</p></article>
       <article class="unc-card">${U.cardHead('Lüftermodus', { ico: 'curve' })}<div class="unc-effects" id="modes"></div><p class="unc-muted" id="whytext"></p></article>
       <article class="unc-card">${U.cardHead('Kurve', { ico: 'activity' })}
         <div id="chart"></div><div id="points"></div>
         <div class="ctl-row">${range('minpct', 0, 50, 20, '%')}<span>Niedrigste Drehzahl</span></div>
         <div class="ctl-row">${range('limcpu', 70, 100, 90, '°C')}<span>CPU-Notfall-Grenze</span></div>
         <div class="ctl-row">${range('limdisk', 40, 65, 55, '°C')}<span>Platten-Notfall-Grenze</span></div>
         <div class="ctl-row">${U.btn({ label: 'Speichern', ico: 'check', tone: 'primary', attrs: 'id="save-fan"' })}<span id="msg-fan" role="status"></span></div></article>
     </section>`,
    `<section class="unc-view" data-view="leds">
       <article class="unc-card">${U.cardHead('Front-LEDs', { ico: 'bulb' })}
         ${U.switchRow({ id: 'led-on', title: 'Front-LEDs mit diesem Dienst steuern', hint: '', hintId: 'led-state' })}
         <p class="unc-note" id="led-na" hidden>Für dieses Gerät gibt es keine LED-Steuerung.</p>
         <div class="looks" id="looks"></div></article>
       <article class="unc-card" id="led-settings">${U.cardHead('Modus und Farben', { ico: 'drives' })}
         <div class="unc-effects" id="led-modes"></div>
         <div class="ctl-row">${range('led-bright', 1, 100, 80, '%')}<span>Helligkeit</span></div>
         <div id="led-manual"></div>
         ${U.switchRow({ id: 'night-on', title: 'Nachtmodus', hint: 'Dimmt oder löscht die LEDs im Zeitfenster.' })}
         <div class="ctl-row">Von <input class="num" id="night-from" type="number" min="0" max="23" aria-label="Von Stunde"> Uhr, bis <input class="num" id="night-to" type="number" min="0" max="23" aria-label="Bis Stunde"> Uhr, Helligkeit <input class="num" id="night-b" type="number" min="0" max="100" aria-label="Helligkeit in der Nacht"> %</div>
         <div class="ctl-row">${U.btn({ label: 'Speichern', ico: 'check', tone: 'primary', attrs: 'id="save-led"' })}<span id="msg-led" role="status"></span></div></article>
     </section>`,
    `<section class="unc-view" data-view="about">
       ${card('Dein Gerät', 'info', '<div id="about-dev"></div>')}
       ${card('Hardware-Prüfung', 'chip', '<div id="about-probe"></div>')}
       ${card('Funktionsweise', 'gear', '<p>Ein statisches Go-Programm liest den Lüfterchip über I/O-Ports und die LEDs über I2C, ein systemd-Dienst regelt alle 2 Sekunden. Das Design der Seite stammt aus dem <a href="https://github.com/ugreen-nas-control/ugreen-nas-control" target="_blank" rel="noopener noreferrer">Unraid-Plugin</a> (MIT).</p>')}
     </section>`,
  ].join('');
}

// ---------- updates ----------
function curveOf(c) {
  if (c.mode === 'bios') return null;
  if (c.mode === 'custom') return c.points.map((p) => [p.temp, p.pct]);
  return PRESETS[c.mode];
}

function paintLeds() {
  const looks = status && status.led && status.led.enabled ? status.led.looks : null;
  if (!looks) return;
  const apply = (el, look) => {
    if (!el || !look) return;
    el.classList.remove('fx-breath', 'fx-blink');
    if (look === 'off') { el.style.background = '#3d444c'; el.style.boxShadow = 'none'; return; }
    const [color, effect] = look.split(' ');
    el.style.background = color;
    el.style.boxShadow = `0 0 8px ${color}`;
    if (effect === 'breath') el.classList.add('fx-breath');
    if (effect === 'blink') el.classList.add('fx-blink');
  };
  const hero = $('hero');
  apply(hero.querySelector('.unc-pled.power'), looks.power);
  apply(hero.querySelector('.unc-pled.lan'), looks.netdev);
  hero.querySelectorAll('.unc-nbay .bar').forEach((bar, i) => apply(bar, looks['disk' + (i + 1)]));
}

function updateOverview(s) {
  const hw = s.hardware;
  const key = JSON.stringify(hw);
  if (hw && hw.bays.length && built.hero !== key) {
    built.hero = key;
    $('hero').innerHTML = U.frontHtml(hw);
  } else if (!hw || !hw.bays.length) {
    $('hero').innerHTML = '<p class="unc-empty">Für dieses Gerät gibt es keine Gehäuseansicht.</p>';
    built.hero = '';
  }
  paintLeds();
  const pills = [];
  if (s.control) pills.push(U.pill({ tone: s.control.active ? 'ok' : 'plain', text: s.control.active ? 'Lüfter: Dienst regelt' : 'Lüfter: Chip-Automatik' }));
  if (s.led) pills.push(U.pill({ tone: s.led.enabled ? 'ok' : 'plain', text: s.led.enabled ? 'LEDs: Dienst steuert' : 'LEDs: aus' }));
  $('ovfoot').innerHTML = `<div class="pillrow">${pills.join('')}</div>`;

  const mon = s.monitor && s.monitor.fans ? s.monitor.fans.filter((f) => f.confirmed && (f.rpm > 0 || f.header === 3)) : [];
  const tiles = mon.length ? mon.map((f) => ({ id: 'h' + f.header, name: 'Gehäuselüfter ' + f.header, rpm: f.rpm, pct: f.duty_pct, auto: f.auto }))
    : (s.fans || []).map((f) => ({ id: f.name, name: f.name, rpm: f.rpm, pct: f.pwm == null ? null : Math.round(f.pwm * 100 / 255), auto: null }));
  $('fantiles').innerHTML = tiles.length ? tiles.map((f) => `<div class="unc-fantile ${f.rpm > 0 ? '' : 'stopped'}">${U.fanIcon({ id: f.id, rpm: f.rpm }, U.icon('fan'))}
      <div class="unc-fantile-text"><strong>${esc(f.name)}</strong><span>${f.auto === true ? 'Automatik des Chips' : f.auto === false ? 'vom Dienst gesetzt' : ''}</span></div>
      <div class="unc-fantile-val"><b>${f.rpm > 0 ? f.rpm + ' <small>U/min</small>' : 'Steht still'}</b><span>${f.pct == null ? '' : f.pct + ' %'}</span></div>${U.meter(f.pct || 0)}</div>`).join('')
    : '<p class="unc-empty">Kein Lüfterchip erkannt. Der Dienst muss mit <code>-monitor</code> laufen.</p>';
  $('fanhint').textContent = s.fan.target_pct == null ? 'Modus BIOS: der Dienst regelt nicht.' : `Die Kurve würde ${Math.round(s.fan.target_pct)} % einstellen: ${REASONS[s.fan.reason] || s.fan.reason}.`;

  const hot = (s.disks || []).reduce((m, d) => (d.temp_c != null && (m == null || d.temp_c > m) ? d.temp_c : m), null);
  const row = (l, v, cls) => `<div class="kv ${cls || ''}"><span>${l}</span><b>${v}</b></div>`;
  $('compute').innerHTML = row('Prozessor', fmt(s.cpu_c, '°C')) + row('Heißeste Platte', fmt(hot, '°C')) +
    (s.disks || []).map((d) => row('/dev/' + d.dev, d.standby ? 'Standby' : fmt(d.temp_c, '°C'), 'sub')).join('');
  const net = (s.hardware && s.hardware.net) || [];
  $('netinfo').innerHTML = net.length ? net.map((n) => row(n.name, n.link ? (n.speed_mbit >= 1000 ? n.speed_mbit / 1000 + ' Gbit/s' : n.speed_mbit + ' Mbit/s') : 'kein Link')).join('') : '<p class="unc-empty">Kein Netzwerkanschluss erkannt.</p>';
}

const REASONS = {
  'CPU temperature unreadable': 'Notfall, CPU-Temperatur nicht lesbar', 'CPU limit reached': 'Notfall, CPU-Grenze erreicht', 'disk limit reached': 'Notfall, Platten-Grenze erreicht',
  'curve follows the CPU': 'die Kurve folgt der CPU', 'curve follows the hottest disk': 'die Kurve folgt der heißesten Platte', 'lowest fan speed held': 'die niedrigste Drehzahl wird gehalten',
  'BIOS mode: the plugin does not regulate': 'BIOS-Modus', 'control is off': 'Steuerung aus',
};

function updateCase(s) {
  const hw = s.hardware;
  const key = JSON.stringify(hw);
  if (built.case === key) return;
  built.case = key;
  const draw = hw && DRAWINGS[hw.model];
  const bays = (hw && hw.bays) || [];
  $('drives').innerHTML = bays.length ? `<div class="unc-dcards">${bays.map((b) => b.present ? driveCard(b) : `<div class="unc-dcard empty"><div class="d-top"><b class="d-bay">${String(b.bay).padStart(2, '0')}</b>${U.pill({ text: 'leer' })}</div></div>`).join('')}</div>`
    : '<p class="unc-empty">Keine Laufwerke an SATA-Anschlüssen erkannt.</p>';
  $('rear').innerHTML = draw ? draw.rear(hw) : '<p class="unc-empty">Für dieses Gerät gibt es keine Rückseitenansicht.</p>';
  $('inside').innerHTML = draw ? draw.inside(hw) : '<p class="unc-empty">Für dieses Gerät gibt es keine Innenansicht.</p>';
  $('insidenote').textContent = draw ? 'Die Wartungsklappe an der Unterseite. Die Nummerierung von RAM und M.2 ist angenommen; bei einer anderen Belegung bitte ein Issue öffnen.' : '';
}

function driveCard(b) {
  const t = b.standby ? '<span class="unc-t na">Standby</span>' : b.temp == null ? '<span class="unc-t na">–</span>' : `<b class="unc-t ${b.temp >= 55 ? 'hot' : b.temp >= 45 ? 'warm' : 'ok'}">${Math.round(b.temp)} °C</b>`;
  const size = b.size_bytes ? (b.size_bytes >= 1e12 ? Math.round(b.size_bytes / 1e12) + ' TB' : Math.round(b.size_bytes / 1e9) + ' GB') : '';
  return `<div class="unc-dcard"><div class="d-top"><b class="d-bay">${String(b.bay).padStart(2, '0')}</b>${U.pill({ text: b.role || b.device || '–' })}</div>
    <div class="d-main"><div class="d-pic ${b.hdd ? 'hdd' : 'ssd'}">${b.hdd ? U.DRIVE_HDD_SVG : U.DRIVE_SSD_SVG}</div>
    <div class="d-info"><strong title="${esc(b.model)}">${esc(b.model || '–')}</strong><span>${esc([size, b.hdd ? 'HDD' : 'SSD'].filter(Boolean).join(' · '))}</span><small class="unc-muted unc-id">${esc(b.device)}</small></div></div>
    <div class="d-temp">${U.meter(!b.standby && b.temp != null ? Math.min(100, b.temp) : 0)}${t}</div></div>`;
}

function updateSensors(s) {
  $('t-disks').tBodies[0].innerHTML = (s.disks || []).map((d) => `<tr><td>/dev/${esc(d.dev)}</td><td>${esc(d.model)}</td><td>${esc(d.size)}</td><td>${d.standby ? 'Standby' : fmt(d.temp_c, '°C')}</td></tr>`).join('');
  const m = s.monitor;
  $('t-mon').tBodies[0].innerHTML = m && m.fans ? m.fans.map((f) => `<tr><td>${f.header}</td><td>${f.rpm || '–'}</td><td>${f.duty_pct == null ? '–' : f.duty_pct + ' %'}</td><td>${f.auto == null ? '–' : f.auto ? 'automatisch' : 'manuell'}</td><td>${f.note ? 'kein PWM-Ausgang bekannt' : f.confirmed ? (f.rpm ? 'Lüfter dreht' : 'kein Lüfter erkannt') : 'im Unraid-Projekt unbestätigt'}</td></tr>`).join('') : '';
  $('mon-note').textContent = m ? (m.error || '') : 'Der Lüfterchip wird nur gelesen, wenn der Dienst mit -monitor läuft.';
  const temps = (m && m.temps) || [];
  $('t-temps').innerHTML = `<div class="kv"><span>CPU</span><b>${fmt(s.cpu_c, '°C')}</b></div>` + temps.map((t, i) => `<div class="kv"><span>Chip-Eingang ${i + 1}</span><b>${t == null ? '–' : t + ' °C'}</b></div>`).join('');
}

function renderChart(s) {
  const c = cfg, X = (t) => 40 + (Math.min(Math.max(t, 30), 80) - 30) * 9.6, Y = (v) => 190 - v * 1.8;
  const pts = curveOf(c);
  let svg = `<svg class="curve" viewBox="0 0 540 230" role="img" aria-label="Lüfterkurve"><rect class="cv-bg" x="40" y="10" width="480" height="180"/>`;
  svg += `<line class="cv-min" x1="40" x2="520" y1="${Y(c.min_pct)}" y2="${Y(c.min_pct)}"/>`;
  if (pts) svg += `<polyline class="cv-ln" points="${[[30, pts[0][1]], ...pts, [80, pts[pts.length - 1][1]]].map(([t, v]) => X(t) + ',' + Y(Math.max(v, c.min_pct))).join(' ')}"/>`;
  if (s && s.cpu_c != null) svg += `<line class="cv-now" x1="${X(s.cpu_c)}" x2="${X(s.cpu_c)}" y1="10" y2="190"/>`;
  svg += [[30, 40], [50, 232], [70, 424]].map(([t, x]) => `<text class="cv-tx" x="${x}" y="208">${t} °C</text>`).join('') + '</svg>';
  $('chart').innerHTML = svg;
}

function buildFanForm() {
  $('modes').innerHTML = MODES.map(([k, n, i, sub]) => `<button type="button" class="unc-effect ${cfg.mode === k ? 'active' : ''}" data-mode="${k}">${U.icon(i)}<strong>${n}</strong><small>${sub}</small></button>`).join('');
  const box = $('points');
  box.innerHTML = cfg.mode === 'custom' ? cfg.points.map((p, i) => `<div class="ctl-row">${range('pt' + i, 0, 100, p.pct, '%')}<span>bei ${p.temp} °C</span></div>`).join('')
    : '<p class="unc-muted">Die Kurve dieses Modus ist fest. Für eigene Werte „Eigene Kurve“ wählen.</p>';
  cfg.points.forEach((p, i) => { const r = $('pt' + i); if (r) bindRange(r, 'fan', (v) => { p.pct = v; renderChart(status); }); });
  for (const [id, set, val] of [['minpct', (v) => (cfg.min_pct = v), cfg.min_pct], ['limcpu', (v) => (cfg.limits.cpu = v), cfg.limits.cpu], ['limdisk', (v) => (cfg.limits.disk = v), cfg.limits.disk]]) {
    const r = $(id); r.value = val; bindRange(r, 'fan', set);
  }
  renderChart(status);
}

function bindRange(r, group, set) {
  const out = $(r.id + '-value'), unit = out.textContent.replace(/^[\d.]+\s*/, '');
  fill(r); out.textContent = r.value + ' ' + unit;
  r.oninput = () => { set(+r.value); fill(r); out.textContent = r.value + ' ' + unit; dirty[group] = true; };
}

function updateFans(s) {
  const c = s.control;
  $('ctl-on').closest('.unc-switch-row').hidden = !c;
  $('ctl-na').hidden = !!c;
  if (c) {
    $('ctl-on').checked = !!s.config.control;
    $('ctl-state').textContent = c.error ? 'Fehler: ' + c.error : c.stalled ? 'Lüfter steht: der Chip regelt wieder selbst' : c.active ? `Regelt: Ziel ${c.target_pct} %, eingestellt ${c.applied_pct} %` : c.enabled ? 'An, wartet (Modus BIOS gibt den Lüfter an den Chip zurück)' : 'Aus: die Automatik des Chips regelt';
  }
  $('whytext').textContent = s.fan.target_pct == null ? 'BIOS-Modus: der Dienst regelt nicht.' : `Die Kurve gibt ${Math.round(s.fan.target_pct)} % vor: ${REASONS[s.fan.reason] || s.fan.reason}.`;
  if (!dirty.fan) { if (!built.fan || JSON.stringify(cfg) !== built.fan) { built.fan = JSON.stringify(cfg); buildFanForm(); } else renderChart(s); } else renderChart(s);
}

function buildLedForm() {
  const l = cfg.led, st = status.led;
  $('led-modes').innerHTML = [['status', 'Status', 'drives', 'Schächte zeigen den Plattenzustand'], ['manual', 'Manuell', 'pen', 'Farbe und Effekt pro LED']]
    .map(([k, n, i, sub]) => `<button type="button" class="unc-effect ${l.mode === k ? 'active' : ''}" data-ledmode="${k}">${U.icon(i)}<strong>${n}</strong><small>${sub}</small></button>`).join('');
  const lb = $('led-bright'); lb.value = l.brightness; bindRange(lb, 'led', (v) => (l.brightness = v));
  const box = $('led-manual');
  box.innerHTML = l.mode === 'manual' ? LEDS.map(([k, n]) => {
    const m = l.manual[k] || (l.manual[k] = { color: '#ffffff', effect: 'static' });
    return `<div class="manual-row"><b>${n}</b><input type="color" data-led="${k}" value="${m.color}" aria-label="Farbe ${n}">${EFFECTS.map(([e, en]) => `<button type="button" class="chip-btn" data-led="${k}" data-effect="${e}" aria-pressed="${m.effect === e}">${en}</button>`).join('')}</div>`;
  }).join('') : '<p class="unc-muted">Status: Power weiß, Netzwerk blau (Link) oder rot, Schächte grün, gelb ab 45 °C, rot ab der Platten-Grenze, gedimmt im Standby, aus ohne Platte. Die Schachtzuordnung folgt der Reihenfolge der SATA-Anschlüsse und ist noch nicht auf dem Gerät bestätigt.</p>';
  $('night-on').checked = l.night.enabled; $('night-from').value = l.night.from; $('night-to').value = l.night.to; $('night-b').value = l.night.brightness;
}

function updateLeds(s) {
  const st = s.led;
  $('led-on').closest('.unc-switch-row').hidden = !st;
  $('led-na').hidden = !!st;
  $('led-settings').hidden = !st;
  if (!st) { $('looks').innerHTML = ''; return; }
  $('led-on').checked = !!s.config.led.enabled;
  $('led-state').textContent = st.error ? 'Fehler: ' + st.error : st.enabled ? (st.night ? 'An, Nachtmodus aktiv' : 'An') : 'Aus: die LEDs behalten ihren letzten Zustand';
  $('looks').innerHTML = LEDS.map(([k, n]) => { const look = (st.looks && st.looks[k]) || '–'; return `<div class="look"><i style="background:${look.startsWith('#') ? look.split(' ')[0] : 'transparent'}"></i><small>${n}<br>${esc(look)}</small></div>`; }).join('');
  if (!dirty.led && built.led !== JSON.stringify(cfg.led)) { built.led = JSON.stringify(cfg.led); buildLedForm(); }
}

function updateAbout(s) {
  const p = s.probe || {}, led = p.led || {}, sio = p.superio || {}, mon = s.monitor;
  const row = (l, v) => `<div class="kv"><span>${l}</span><b>${esc(v)}</b></div>`;
  $('about-dev').innerHTML = row('Modell', s.model || 'unbekannt') + row('Lüfterchip', mon && mon.base ? 'IT8613E bei ' + mon.base : 'nicht gelesen') + row('LED-Controller', led.chip_id ? `Kennung ${led.chip_id}${led.match ? ' (passt)' : ''} bei ${led.addr}${led.bus ? ' auf ' + led.bus : ''}` : 'nicht gelesen');
  $('about-probe').innerHTML = row('Super-I/O', !sio.checked ? 'nicht geprüft (-probe-superio)' : sio.chip_id ? `${sio.chip_id}${sio.chip ? ' (' + sio.chip + ')' : ''} an Port ${sio.port}` : sio.error || 'nicht gelesen') +
    row('i2c-dev', (s.leds && s.leds.i2c_dev_module) ? 'verfügbar' : 'nicht verfügbar') + row('I2C-Busse', (s.leds && s.leds.i2c_buses || []).join(', ') || 'keine');
}

// ---------- events ----------
async function post(body) {
  const r = await fetch('api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  return { ok: r.ok, body: await r.json() };
}

function bindEvents() {
  $('theme').onclick = () => {
    themePref = { auto: 'light', light: 'dark', dark: 'auto' }[themePref];
    try { localStorage.setItem('ugreen-theme', themePref); } catch (e) { /* private mode */ }
    applyTheme();
  };
  lightMq.addEventListener('change', applyTheme);
  $('modes').onclick = (e) => { const b = e.target.closest('[data-mode]'); if (!b) return; cfg.mode = b.dataset.mode; if (cfg.mode === 'custom' && !cfg.points.length) cfg.points = PRESETS.standard.map(([temp, pct]) => ({ temp, pct })); dirty.fan = true; built.fan = ''; buildFanForm(); };
  $('save-fan').onclick = async () => { const r = await post(cfg); $('msg-fan').textContent = r.ok ? 'Gespeichert' : r.body.error; if (r.ok) { cfg = r.body; dirty.fan = false; built.fan = ''; } };
  $('ctl-on').onchange = async (e) => {
    const want = e.target.checked;
    if (want && !confirm('Der Dienst schreibt dann alle 2 Sekunden in den Lüfterchip und gibt die Werte beim Beenden an den Chip zurück. Einschalten?')) { e.target.checked = false; return; }
    const r = await post(Object.assign({}, status.config, { control: want }));
    if (!r.ok) { e.target.checked = !want; $('ctl-state').textContent = r.body.error; return; }
    cfg.control = want;
  };
  $('led-modes').onclick = (e) => { const b = e.target.closest('[data-ledmode]'); if (!b) return; cfg.led.mode = b.dataset.ledmode; dirty.led = true; built.led = ''; buildLedForm(); };
  $('led-manual').oninput = (e) => { if (e.target.dataset.led) { cfg.led.manual[e.target.dataset.led].color = e.target.value; dirty.led = true; } };
  $('led-manual').onclick = (e) => { const b = e.target.closest('[data-effect]'); if (!b) return; cfg.led.manual[b.dataset.led].effect = b.dataset.effect; dirty.led = true; buildLedForm(); };
  $('night-on').onchange = (e) => { cfg.led.night.enabled = e.target.checked; dirty.led = true; };
  for (const [id, key] of [['night-from', 'from'], ['night-to', 'to'], ['night-b', 'brightness']]) $(id).oninput = (e) => { cfg.led.night[key] = +e.target.value; dirty.led = true; };
  $('led-on').onchange = async (e) => {
    const want = e.target.checked;
    if (want && !confirm('Der Dienst schreibt dann die LED-Farben in den LED-Controller. Beim Ausschalten behalten die LEDs ihren letzten Zustand. Einschalten?')) { e.target.checked = false; return; }
    const r = await post(Object.assign({}, status.config, { led: Object.assign({}, cfg.led, { enabled: want }) }));
    if (!r.ok) { e.target.checked = !want; $('led-state').textContent = r.body.error; return; }
    cfg.led.enabled = want;
  };
  $('save-led').onclick = async () => { const r = await post(cfg); $('msg-led').textContent = r.ok ? 'Gespeichert' : r.body.error; if (r.ok) { cfg = r.body; dirty.led = false; built.led = ''; } };
}

// ---------- poll ----------
async function poll() {
  try {
    const s = await (await fetch('api/status')).json();
    if (s.error) { $('notice').innerHTML = `<p class="unc-note is-warn is-box is-icon">${ico('alert')}<div>${esc(s.error)}</div></p>`; $('online').textContent = 'Nicht angemeldet'; $('online').className = 'unc-pill is-lg is-bad'; return; }
    $('notice').innerHTML = '';
    s.disks = s.disks || []; s.fans = s.fans || []; s.leds = s.leds || {};
    status = s;
    $('model').textContent = s.model || 'UGREEN NAS';
    const tag = PLATFORMS[s.platform];
    $('tag').hidden = !tag;
    if (tag) { $('tag').textContent = tag[0]; $('tag').title = tag[1]; }
    setFavicon(tag && tag[2]);
    $('online').textContent = 'Online'; $('online').className = 'unc-pill is-lg is-ok';
    $('demo').hidden = !s.demo;
    if (!cfg) cfg = s.config;
    if (!dirty.fan && !dirty.led) cfg = s.config;
    updateOverview(s); updateCase(s); updateSensors(s); updateFans(s); updateLeds(s); updateAbout(s);
  } catch (e) { $('online').textContent = 'Offline'; $('online').className = 'unc-pill is-lg is-bad'; }
}

buildNav(); buildViews(); bindEvents();
applyTheme();
show(VIEWS.flatMap(([, i]) => i).some((x) => x[0] === location.hash.slice(1)) ? location.hash.slice(1) : 'overview');
poll(); setInterval(poll, 2000);
