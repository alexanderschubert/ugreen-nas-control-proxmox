'use strict';
// The page. Markup and styles come from the Unraid plugin (vendor/): cards, switches, buttons, pills and the drawings of the case.
const U = window.UncUI;
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const ico = (name) => `<span class="unc-ico">${U.icon(name)}</span>`;

const VIEWS = [
  ['Cockpit', [['overview', 'Übersicht', 'home', 'Gehäuse, Kühlung und Temperaturen auf einen Blick.'], ['case', 'Gehäuse', 'box', 'Die Laufwerke im Einzelnen, die Rückseite und der Innenraum.'], ['sensors', 'Sensoren', 'thermo', 'Temperaturen, Platten und der Lüfterchip.']]],
  ['Lüfter', [['fans', 'Lüfter', 'curve', 'Modus und Kurve. Gespeichert wird mit „Speichern“ unten.'], ['history', 'Verlauf', 'activity', 'Was der Lüfter getan hat und welche Temperatur ihn gesteuert hat.'], ['safety', 'Sicherheit', 'shield', 'Grenzen, die immer vor den Kurven gelten (nicht im BIOS-Modus).']]],
  ['LEDs', [['leds', 'LED-Übersicht', 'bulb', 'Farben, Effekte und Laufwerksstatus der Front-LEDs.'], ['drives', 'Laufwerksstatus', 'drives', 'Welche Platte in welchem Schacht steckt und was die LED dazu zeigt.'], ['night', 'Nachtmodus', 'clock', 'Die LEDs zu festen Zeiten dimmen oder ausschalten.']]],
  ['System', [['feedback', 'Rückmeldung', 'chat', 'Sag, was auf deinem Gerät funktioniert, und schick die Daten in wenigen Klicks.'], ['about', 'Über', 'info', 'Was der Dienst erkannt hat.']]],
];
const MODES = [['bios', 'BIOS', 'bios', 'Feste Werte, keine Regelung'], ['quiet', 'Leise', 'leaf', 'Zurückhaltend, ab 20 %'], ['standard', 'Standard', 'gauge', 'Ausgewogen, ab 25 %'],
  ['performance', 'Leistung', 'flame', 'Kühler, lauter, ab 35 %'], ['full', 'Volle Drehzahl', 'max', 'Immer 100 %'], ['custom', 'Eigene Kurve', 'pen', 'Deine eigenen Kurven']];
const PRESETS = { quiet: [[40, 20], [50, 30], [60, 55], [70, 100]], standard: [[40, 25], [50, 40], [60, 65], [70, 100]], performance: [[40, 35], [50, 55], [60, 80], [70, 100]], full: [[0, 100], [100, 100]] };
const LEDS = [['power', 'Power-LED'], ['netdev', 'Netzwerk-LED'], ['disk1', 'Schacht 1'], ['disk2', 'Schacht 2']];
const EFFECTS = [['static', 'Statisch', 'bulb', 'Einfarbig'], ['breath', 'Atmen', 'activity', 'Sanft auf- und abblenden'], ['blink', 'Blinken', 'bell', 'Gleichmäßig an und aus'], ['off', 'Aus', 'power', 'LEDs ausschalten']];
const SPEEDS = [[10, '10 Mbit/s'], [100, '100 Mbit/s'], [1000, '1 Gbit/s'], [2500, '2,5 Gbit/s'], [5000, '5 Gbit/s'], [10000, '10 Gbit/s']];
const SPEED_DEFAULT = { 10: '#ff3b30', 100: '#ffffff', 1000: '#ffa000', 2500: '#00c853', 5000: '#00c8c8', 10000: '#ffffff' };
// The steps the page offers per model: the DXP2800 has a 2.5 Gbit/s port, nothing faster.
const SPEED_SHOWN = { DXP2800: [1000, 2500] };
const LED_DEFAULT = { power: '#ffffff', netdev: '#2f7fd1', disk1: '#2e9d4f', disk2: '#2e9d4f' };
// Models whose rear and inside drawings are known.
const PLATFORMS = { pbs: ['PBS', 'Proxmox Backup Server', 'PBS'], pve: ['PVE', 'Proxmox Virtual Environment', 'PVE'], proxmox: ['Proxmox', 'Proxmox VE und Backup Server', 'PX'] };
const DRAWINGS = { DXP2800: { rear: (hw) => U.rear2800Html(hw, 'LAN 2.5G'), inside: (hw) => U.inside2800gtHtml(hw) } };

let status = null, cfg = null, view = 'overview';
const dirty = { fan: false, led: false };
const built = {};

const shortCpu = (n) => String(n || '').replace(/\((R|TM)\)/gi, '').replace(/\bCPU\b/g, '').replace(/@\s*[\d.]+\s*GHz/i, '').replace(/\s+/g, ' ').trim();
const ramText = (mb) => (mb >= 1024 ? Math.round(mb / 1024) + ' GB' : mb + ' MB');
const fmt = (v, unit) => (v == null ? '–' : Math.round(v) + ' ' + unit);
const range = (id, min, max, value, unit) => U.rangeField({ id, min, max, value, unit });
const fill = (el) => el.style.setProperty('--fill', ((el.value - el.min) / (el.max - el.min)) * 100 + '%');
const card = (title, ico, body, actions) => `<article class="unc-card">${U.cardHead(title, { ico, actions })}${body}</article>`;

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
  updateSaveBar();
  if (id === 'history') loadHistory();
  if (id === 'about') loadUpdate();
  if (id === 'feedback' && status) { $('fb-intro').textContent = `Hast du den Dienst auf deinem ${status.model || 'Gerät'} ausprobiert? Sag, was funktioniert. So lernen wir, was auf deinem Modell läuft.`; buildFeedback(); }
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
       <article class="unc-card unc-ov-cpu">${U.cardHead('Prozessor und Speicher', { ico: 'chip' })}<div id="cpuinfo" class="unc-ov-lines"></div><button type="button" class="led-link ov-more" data-nav-go="case">Innenraum</button></article>
       <article class="unc-card unc-ov-compute">${U.cardHead('Temperaturen', { ico: 'thermo' })}<div id="compute"></div></article>
       <article class="unc-card unc-ov-net">${U.cardHead('Netzwerk', { ico: 'net' })}<div id="netinfo"></div><button type="button" class="led-link ov-more" data-nav-go="case">Rückseite</button></article>
     </div></section>`,
    `<section class="unc-view" data-view="case">
       ${card('Laufwerke', 'drives', '<div id="drives"></div>', U.btn({ label: 'Schacht-LEDs und Identifizieren', ico: 'drives', small: true, attrs: 'data-nav-go="drives"' }))}
       ${card('Rückseite', 'rear', '<div class="unc-stage" id="rear"></div>', U.btn({ label: 'Lüftereinstellungen', ico: 'curve', small: true, attrs: 'data-nav-go="fans"' }))}
       ${card('Innenraum', 'board', '<div class="unc-stage board-svg" id="inside"></div><p class="unc-note" id="insidenote"></p>')}
     </section>`,
    `<section class="unc-view" data-view="sensors">
       <div class="sn-top" id="sn-top"></div>
       <article class="unc-card">${U.cardHead('Prozessor und Mainboard', { ico: 'chip' })}<div class="sn-list sn-two" id="sn-cpu"></div></article>
       <article class="unc-card" id="sn-nvme-card">${U.cardHead('NVMe-SSDs', { ico: 'm2' })}<div class="sn-list" id="sn-nvme"></div></article>
       <article class="unc-card">${U.cardHead('Laufwerke', { ico: 'drives' })}<div class="sn-list sn-two" id="sn-disks"></div><p class="unc-note" id="sn-disk-note"></p></article>
       <article class="unc-card">${U.cardHead('Netzwerk', { ico: 'net' })}<div class="sn-list" id="sn-net"></div></article>
       <article class="unc-card">${U.cardHead('Arbeitsspeicher', { ico: 'ram' })}<div class="sn-list sn-two" id="sn-ram"></div><p class="unc-note">Die Speichermodule haben keinen Temperatursensor, es gibt also nichts zu lesen.</p></article>
       <article class="unc-card">${U.cardHead('Lüfterchip IT8613E', { ico: 'fan' })}<div class="unc-table-wrap"><table class="unc-table" id="t-mon"><thead><tr><th>Anschluss</th><th>U/min</th><th>Leistung</th><th>Modus</th><th>Hinweis</th></tr></thead><tbody></tbody></table></div><p class="unc-muted" id="mon-note"></p><div id="t-temps"></div></article>
     </section>`,
    `<section class="unc-view" data-view="fans">
       <article class="unc-card">${U.cardHead('Lüftersteuerung', { ico: 'gear' })}
         ${U.switchRow({ id: 'ctl-on', title: 'Lüftersteuerung dieses Dienstes einschalten', hint: '', hintId: 'ctl-state' })}
         <p class="unc-note" id="ctl-na" hidden>Für dieses Gerät gibt es keine Lüftersteuerung. Sie setzt eine bestätigte Verdrahtung voraus.</p></article>
       <article class="unc-card" id="fan-main">
         <div class="unc-fantiles" id="fan-tiles"></div>
         <h3>Lüftermodus</h3>
         <div class="unc-effects" id="modes"></div>
         <p class="unc-muted" id="mode-desc"></p>
         <div class="fan-curve-head"><h3 id="curve-title">Kurve</h3><span id="customize-wrap">${U.btn({ label: 'Diese Kurve anpassen', ico: 'pen', small: true, attrs: 'id="customize"' })}</span></div>
         <p class="unc-muted" id="whytext"></p>
         <div class="fan-curve-box"><div id="chart"></div><div id="points"></div></div>
         <h3>Für alle Kurven</h3>
         <div class="fan-all"><strong>Niedrigste Drehzahl</strong>
           <div class="ctl-row">${range('minpct', 0, 50, 20, '%')}</div>
           <p class="unc-muted">Kein Lüfter läuft langsamer als dies, auch wenn eine Kurve weniger sagt. Auf dem DXP2800 gilt zusätzlich die Untergrenze des Dienstes von 25 %.</p></div>
         <p><button type="button" class="led-link" data-nav-go="safety">Notfall-Grenzen: Seite Sicherheit</button></p></article>
     </section>`,
    `<section class="unc-view" data-view="history">
       <article class="unc-card">${U.cardHead('Lüfterverlauf', { ico: 'activity', actions: '<span class="hist-range" id="hist-range"><button type="button" class="unc-btn small primary" data-range="1h">1 Stunde</button><button type="button" class="unc-btn small" data-range="24h">24 Stunden</button></span>' })}
         <p class="unc-muted hist-note" id="hist-note"></p>
         <div class="hist-legend"><b>Gesteuert von</b><span><i class="sw" style="background:#a78bfa"></i>CPU</span><span><i class="sw" style="background:#3b82f6"></i>Platten</span><span><i class="sw" style="background:#ef4444"></i>Notfall</span>
           <b>Temperatur °C</b><span><i class="ln" style="border-top:2px solid #a78bfa"></i>CPU</span><span><i class="ln" style="border-top:2px solid #3b82f6"></i>Heißeste Platte</span><span><i class="ln" style="border-top:5px solid #8b95a1;opacity:.55"></i>Eingang, der den Lüfter steuert</span></div>
         <div class="hist-card"><div class="hist-head"><strong>Gehäuselüfter</strong><span class="unc-muted" id="hist-now"></span></div><div id="hist-driver"></div><div id="hist-charts"></div></div>
         <details class="hist-table"><summary>Als Tabelle anzeigen</summary><div class="unc-table-wrap"><table class="unc-table"><thead><tr><th>Zeit</th><th>Drehzahl %</th><th>U/min</th><th>CPU °C</th><th>Platte °C</th><th>Gesteuert von</th></tr></thead><tbody id="hist-rows"></tbody></table></div></details></article>
     </section>`,
    `<section class="unc-view" data-view="safety">
       <article class="unc-card">${U.cardHead('Notfall: alle Lüfter auf 100 %', { ico: 'shield' })}
         <div class="safe-row"><span class="safe-ico">${ico('chip')}</span><div class="safe-info"><strong>CPU</strong><small class="unc-muted" id="safe-cpu-now"></small><span id="safe-cpu-bar"></span></div>${range('limcpu', 70, 100, 90, '°C')}</div>
         <div class="safe-row"><span class="safe-ico">${ico('drives')}</span><div class="safe-info"><strong>Festplatten</strong><small class="unc-muted" id="safe-disk-now"></small><span id="safe-disk-bar"></span></div>${range('limdisk', 40, 65, 55, '°C')}</div>
         <p class="unc-note">Eine CPU-Temperatur, die nicht gelesen werden kann, setzt ebenfalls alle Lüfter auf 100 %.</p></article>
       <article class="unc-card">${U.cardHead('Lüfter steht', { ico: 'alert' })}
         <p class="unc-muted">Meldet der Lüfter, dem der Dienst eine Drehzahl vorgibt, 0 U/min, gibt der Dienst den Lüfterkopf an die Automatik des Chips zurück und zeigt die Warnung in der Lüftersteuerung.</p></article>
     </section>`,
    `<section class="unc-view" data-view="leds">
       <article class="unc-card">${U.cardHead('Front-LEDs', { ico: 'bulb' })}
         ${U.switchRow({ id: 'led-on', title: 'Front-LEDs mit diesem Dienst steuern', hint: '', hintId: 'led-state' })}
         <p class="unc-note" id="led-na" hidden>Für dieses Gerät gibt es keine LED-Steuerung.</p>
         <p class="unc-muted">Beim Ausschalten behalten die LEDs ihren letzten Zustand, bis der Strom getrennt wird.</p></article>
       <div id="led-body" class="led-grid"><div class="led-col">
         <article class="unc-card"><h2 id="led-mode-title">Modus</h2>
           <select id="led-mode" aria-labelledby="led-mode-title"><option value="status">Laufwerksstatus anzeigen</option><option value="manual">Manuell</option></select>
           <p class="unc-muted" id="led-mode-hint"></p></article>
         <article class="unc-card"><h2>System-LEDs</h2>
           <div id="led-sys"></div>
           ${U.switchRow({ id: 'speed-on', title: 'Netzwerk-LED nach Verbindungsgeschwindigkeit färben', hint: 'Die Farbe zeigt die ausgehandelte Geschwindigkeit, zum Beispiel 1 statt 2,5 Gbit/s bei einem schlechten Kabel. Gilt im Statusmodus.' })}
           <div class="led-speeds" id="led-speeds" hidden></div>
           <p class="unc-muted led-small" id="led-speed-rest" hidden>Langsamere Verbindungen: 100 Mbit/s weiß, 10 Mbit/s rot.</p>
           <p class="unc-note" id="led-speed-now" hidden></p>
           <div class="led-row led-bright"><span class="led-name">Helligkeit</span>${range('led-bright', 1, 100, 80, '%')}</div>
           <p class="unc-muted led-small">Die Helligkeit gilt für alle LEDs.</p>
           <h3 id="fx-sys-title"></h3>
           <div class="unc-effects" id="fx-sys"></div></article>
         <article class="unc-card"><h2>Laufwerks-LEDs</h2>
           <p class="unc-note" id="led-drive-note"></p>
           <div id="led-drives"></div>
           <details class="led-bays"><summary>Einzelne Schächte</summary><div id="led-bays"></div></details>
           <div id="fx-drv-wrap"><h3>Effekt</h3><div class="unc-effects" id="fx-drv"></div></div></article>
         </div><div class="led-col led-side">
         <article class="unc-card"><h2>Vorschau</h2>
           <div class="unc-hero led-preview" id="led-hero"></div>
           <p class="unc-muted" id="led-night-note" hidden></p>
           <div class="ctl-row">${U.btn({ label: 'Speichern', ico: 'check', tone: 'primary', attrs: 'id="save-led"' })}${U.btn({ label: 'Auf Standard zurücksetzen', ico: 'reset', attrs: 'id="reset-led"' })}<span id="msg-led" role="status"></span></div></article>
         </div></div>
     </section>`,
    `<section class="unc-view" data-view="drives">
       <article class="unc-card">${U.cardHead('Zuordnung und Status', { ico: 'drives' })}
         <p class="unc-muted">Welche Platte in welchem Schacht steckt und was die LED des Schachts zeigt. „Identifizieren“ lässt die LED eines Schachts 30 Sekunden weiß blinken.</p>
         <p class="unc-note is-warn" id="bay-hint">Schacht n ist der SATA-Anschluss ataN (wie im Unraid-Plugin; die Zeile unter dem Namen zeigt den Anschluss). Für dieses Modell ist das noch nicht mit „Identifizieren“ bestätigt. Kontrolliere sie mit „Identifizieren“: Blinkt der richtige Schacht?</p>
         <div class="led-bays-list" id="bay-list"></div></article>
       <article class="unc-card">${U.cardHead('Statusanzeige', { ico: 'bulb' })}
         <p class="unc-muted">Im Statusmodus zeigt die LED eines Schachts:</p>
         <div class="legend" id="bay-legend"></div>
         <p class="unc-muted">Warnschwellen: gelb ab 45 °C, rot ab der Platten-Grenze (<span id="bay-limit">55</span> °C, unter Lüfter einstellbar). Optionen wie SMART-Warnungen oder Blinken bei Plattenaktivität gibt es noch nicht.</p></article>
     </section>`,
    `<section class="unc-view" data-view="night">
       <article class="unc-card">${U.cardHead('Nachtmodus', { ico: 'clock' })}
         <p class="unc-muted">Dimmt oder löscht die LEDs jeden Tag zur gleichen Zeit, auch über Mitternacht, zum Beispiel von 22:00 bis 07:00. Im Statusmodus folgen die Laufwerks- und die Netzwerk-LED.</p>
         ${U.switchRow({ id: 'night-on', title: 'Nachtmodus einschalten', hint: '', hintId: 'night-state' })}
         <div class="led-night">
           <label for="night-from">Beginn</label><select id="night-from"></select>
           <label for="night-to">Ende</label><select id="night-to"></select>
           <label for="night-action">Verhalten</label><select id="night-action"><option value="dim">Dimmen</option><option value="off">Ausschalten</option></select>
           <label for="night-b" id="night-b-label">Helligkeit in der Nacht</label><div>${range('night-b', 1, 100, 10, '%')}</div>
         </div>
         <div class="ctl-row">${U.btn({ label: 'Speichern', ico: 'check', tone: 'primary', attrs: 'id="save-night"' })}<span id="msg-night" role="status"></span></div></article>
     </section>`,
    `<section class="unc-view" data-view="feedback">
       <article class="unc-card">${U.cardHead('Rückmeldung', { ico: 'chat' })}
         <h3><span class="fb-n">1.</span> Dein Gerät</h3>
         <p class="unc-muted" id="fb-intro"></p>
         <div class="fb-items" id="fb-items"></div>
         <label class="fb-label" for="fb-comment">Kommentar (optional)</label>
         <textarea id="fb-comment" class="fb-text" rows="3" maxlength="1500"></textarea>
         <p class="unc-note">@Namen und #Nummern werden als einfacher Text gesendet: niemand wird benachrichtigt und nichts verlinkt.</p>
         <h3><span class="fb-n">2.</span> Daten sammeln</h3>
         <p class="unc-muted">Fasst Modell, Versionen, LEDs, Lüfter und Busse dieses NAS zusammen. Nur lesend, es verlässt nichts das NAS.</p>
         <div class="ctl-row">${U.btn({ label: 'Daten sammeln', ico: 'activity', attrs: 'id="fb-collect"' })}</div>
         <pre class="fb-pre" id="fb-pre" hidden></pre>
         <div class="ctl-row" id="fb-copyrow" hidden>${U.btn({ label: 'Kopieren', ico: 'copy', small: true, attrs: 'id="fb-copy"' })}<span id="fb-copied" role="status"></span></div>
         <h3><span class="fb-n">3.</span> Senden</h3>
         <p class="unc-muted">Öffnet ein vorausgefülltes GitHub-Issue. Gesendet wird erst, wenn du es dort abschickst.</p>
         <div class="ctl-row"><a class="unc-btn primary" id="fb-issue" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('check')}</span>GitHub-Issue erstellen</a><a class="unc-btn" href="https://github.com/alexanderschubert/ugreen-nas-control-proxmox/issues/new/choose" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('alert')}</span>Problem melden</a></div>
         <p class="unc-note">Im Issue stehen Modell, Dienst-, Proxmox- und Kernelversion, deine Antworten, die Kurzfassung der Prüfung und dein Kommentar. Die vollständigen Daten gehen nur hinaus, wenn du sie selbst einfügst: Sie enthalten keine Seriennummern, IP- oder MAC-Adressen, Rechner- oder Plattennamen.</p></article>
     </section>`,
    `<section class="unc-view" data-view="about">
       <article class="unc-card">${U.cardHead('Dein Gerät', { ico: 'box' })}<div id="about-dev"></div></article>
       <article class="unc-card">${U.cardHead('System', { ico: 'info' })}<div class="about-kv" id="about-sys"></div></article>
       <article class="unc-card" id="upd-card">${U.cardHead('Aktualisierung und Kanal', { ico: 'download' })}<div id="upd-body"></div></article>
       <article class="unc-card about-project">
         <div class="about-title"><img src="logo.svg" alt="" width="76" height="76"><div><h2>UGREEN NAS Control für Proxmox</h2><p class="unc-muted">Lüfter- und LED-Steuerung und Systeminfo für UGREEN-NAS unter Proxmox Backup Server und Proxmox VE</p><div class="about-chips" id="about-chips"></div></div></div>
         <div class="about-tiles">
           <a class="about-tile" href="https://github.com/alexanderschubert/ugreen-nas-control-proxmox" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('download')}</span><span><strong>GitHub</strong><small>Quellcode, Releases und Änderungen</small></span></a>
           <a class="about-tile" href="https://github.com/alexanderschubert/ugreen-nas-control-proxmox/issues/new/choose" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('alert')}</span><span><strong>Problem melden</strong><small>Fehler und Modellberichte als Issue</small></span></a>
           <a class="about-tile" href="https://github.com/ugreen-nas-control/ugreen-nas-control/discussions" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('chat')}</span><span><strong>Fragen und Austausch</strong><small>Diskussionen zum Unraid-Plugin und zu dessen Hardware</small></span></a>
         </div>
         <p class="unc-muted">Hilf dem Projekt: Testberichte und Testgeräte werden gebraucht. Bestätige dein Gerät mit einem Issue.</p>
         <div class="about-kv">
           <span>Funktionsweise</span><span>Ein statisches Go-Programm liest den Lüfterchip (ITE IT8613E) direkt über I/O-Ports und den LED-Controller über I²C, ohne Kernelmodul. Ein systemd-Dienst regelt alle 2 Sekunden. Beim Beenden oder Deinstallieren bekommt der Lüfter die Werte des Chips zurück.</span>
           <span>Betreuer</span><span><a href="https://github.com/alexanderschubert" target="_blank" rel="noopener noreferrer">Alexander Schubert</a></span>
           <span>Dank an</span><span><a href="https://github.com/miskcoo/ugreen_leds_controller" target="_blank" rel="noopener noreferrer">miskcoo</a> (Protokoll und Schachtzuordnung der LED-Steuerung), das <a href="https://github.com/ugreen-nas-control/ugreen-nas-control" target="_blank" rel="noopener noreferrer">Unraid-Plugin</a> mit seinen Betreuern und alle, die getestet haben.</span>
         </div></article>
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
  if (looks) paintLedsOn($('hero'), looks);
}

function paintLedsOn(hero, looks) {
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
  apply(hero.querySelector('.unc-pled.power'), looks.power);
  apply(hero.querySelector('.unc-pled.lan'), looks.netdev);
  hero.querySelectorAll('.unc-nbay .bar').forEach((bar, i) => apply(bar, looks['disk' + (i + 1)]));
}

function fanTiles(s) {
  const mon = s.monitor && s.monitor.fans ? s.monitor.fans.filter((f) => f.confirmed && (f.rpm > 0 || f.header === 3)) : [];
  const tiles = mon.length ? mon.map((f) => ({ id: 'h' + f.header, name: 'Gehäuselüfter ' + f.header, rpm: f.rpm, pct: f.duty_pct, auto: f.auto }))
    : (s.fans || []).map((f) => ({ id: f.name, name: f.name, rpm: f.rpm, pct: f.pwm == null ? null : Math.round(f.pwm * 100 / 255), auto: null }));
  return tiles.length ? tiles.map((f) => `<div class="unc-fantile ${f.rpm > 0 ? '' : 'stopped'}">${U.fanIcon({ id: f.id, rpm: f.rpm }, U.icon('fan'))}
      <div class="unc-fantile-text"><strong>${esc(f.name)}</strong><span>${f.auto === true ? 'Automatik des Chips' : f.auto === false ? 'vom Dienst gesetzt' : ''}</span></div>
      <div class="unc-fantile-val"><b>${f.rpm > 0 ? f.rpm + ' <small>U/min</small>' : 'Steht still'}</b><span>${f.pct == null ? '' : f.pct + ' %'}</span></div>${U.meter(f.pct || 0)}</div>`).join('')
    : '<p class="unc-empty">Kein Lüfterchip erkannt. Der Dienst muss mit <code>-monitor</code> laufen.</p>';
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
  const nvme = (s.hardware && s.hardware.nvme) || [];
  const warmSsd = (n) => (n.readings || []).some((r) => r.c >= TEMP_AT.nvme[0]) || (n.temp != null && n.temp >= TEMP_AT.nvme[0]);
  const m2 = nvme.map((n) => `<span class="ov-m2">${ico('m2')}<small>${esc((n.slot || 'm2').toUpperCase().replace('M2-', 'M.2-'))}</small>${tempB(n.temp, 'nvme')}${warmSsd(n) ? `<span class="ov-warn" title="Ein Sensor der SSD ist warm">${ico('alert')}</span>` : ''}</span>`).join('');
  const l = s.config.led, hr = (h) => String(h).padStart(2, '0') + ':00', night = !!(s.led && s.led.enabled && s.led.night);
  const ledText = s.led && s.led.enabled ? (night ? `LEDs · Nachtmodus aktiv bis ${hr(l.night.to)}${l.night.brightness === 0 ? ', aus' : ', ' + l.night.brightness + ' %'}` : `LEDs ${l.mode === 'manual' ? 'Manuell' : 'Status'} · ${l.brightness} %${l.night.enabled ? ' · Nachtmodus ' + hr(l.night.from) + '–' + hr(l.night.to) : ''}`) : 'LEDs aus';
  const np = $('night');
  np.hidden = !night;
  if (night) np.innerHTML = `${ico('clock')} Nachtmodus bis ${hr(l.night.to)}`;
  $('ovfoot').innerHTML = (m2 ? `<div class="ov-m2row">${m2}</div>` : '') +
    `<div class="ov-linkrow"><button type="button" class="led-link" data-nav-go="drives">Laufwerksdetails</button><span class="pillrow">${s.control ? U.pill({ tone: s.control.active ? 'ok' : 'plain', text: s.control.active ? 'Lüfter: Dienst regelt' : 'Lüfter: Chip-Automatik' }) : ''}${s.led ? `<button type="button" class="unc-pill is-btn${night ? ' is-night' : s.led.enabled ? ' is-ok' : ''}" data-nav-go="leds">${ico('bulb')} ${esc(ledText)}</button>` : ''}</span></div>`;

  $('fantiles').innerHTML = fanTiles(s);
  $('fanhint').textContent = s.fan.target_pct == null ? 'Modus BIOS: der Dienst regelt nicht.' : `Die Kurve würde ${Math.round(s.fan.target_pct)} % einstellen: ${REASONS[s.fan.reason] || s.fan.reason}.`;

  const hot = (s.disks || []).reduce((m, d) => (d.temp_c != null && (m == null || d.temp_c > m) ? d.temp_c : m), null);
  const row = (l, v, cls) => `<div class="kv ${cls || ''}"><span>${l}</span><b>${v}</b></div>`;
  $('compute').innerHTML = row('Prozessor', fmt(s.cpu_c, '°C')) + row('Heißeste Platte', fmt(hot, '°C')) +
    (s.disks || []).map((d) => row('/dev/' + d.dev, d.standby ? 'Standby' : fmt(d.temp_c, '°C'), 'sub')).join('');
  const hwm = s.hardware || {}, modules = hwm.memory || [], filled = modules.filter((m) => m.size_mb > 0);
  const ramMb = filled.reduce((n, m) => n + m.size_mb, 0), mt = filled[0] && (filled[0].configured_mt || filled[0].speed_mt);
  $('cpuinfo').innerHTML = `<p class="unc-ov-main">${ico('chip')}<strong>${esc(shortCpu(hwm.cpu) || 'Prozessor unbekannt')}</strong>${hwm.threads ? ` <span class="unc-muted">${hwm.threads} Threads</span>` : ''}</p>` +
    (ramMb ? `<p class="unc-ov-ram" title="${esc(filled[0].manufacturer || '')}">${ico('ram')}<strong>${ramText(ramMb)} ${esc(filled[0].type || '')}</strong>
      <span class="unc-dimms">${modules.map((m) => `<span class="${m.size_mb ? '' : 'empty'}">${m.size_mb ? ramText(m.size_mb) : '–'}</span>`).join('')}</span>${mt ? `<span class="unc-muted">${mt} MT/s</span>` : ''}</p>`
      : '<p class="unc-empty">Die Speichermodule sind nicht lesbar (der Dienst braucht Root-Rechte und SMBIOS).</p>');
  const net = hwm.net || [];
  const nicTemp = (t) => `<b class="unc-t ${t >= 85 ? 'hot' : t >= 70 ? 'warm' : 'ok'}">${Math.round(t)} °C</b>`;
  $('netinfo').innerHTML = net.length ? net.map((n) => `<div class="kv"><span>${esc(n.name)}</span><b>${n.link ? (n.speed_mbit >= 1000 ? String(n.speed_mbit / 1000).replace('.', ',') + ' Gbit/s' : n.speed_mbit + ' Mbit/s') : 'kein Link'}${n.temp_c != null && n.link ? ' &nbsp;' + nicTemp(n.temp_c) : ''}</b></div>`).join('') : '<p class="unc-empty">Kein Netzwerkanschluss erkannt.</p>';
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

const TEMP_AT = { cpu: [70, 85], disk: [45, 55], nvme: [60, 75], other: [60, 80] };
const tempB = (t, kind) => (t == null ? '<b class="unc-t na">–</b>' : `<b class="unc-t ${t >= TEMP_AT[kind][1] ? 'hot' : t >= TEMP_AT[kind][0] ? 'warm' : 'ok'}">${Math.round(t)} °C</b>`);
const snRow = (ico, name, sub, right) => `<div class="sn-row"><span class="sn-ico">${ico}</span><div class="sn-name"><strong>${name}</strong><small class="unc-muted">${sub}</small></div><div class="sn-val">${right}</div></div>`;
const snRead = (label, v, kind) => `<span class="sn-read"><small>${esc(label)}</small>${tempB(v, kind)}</span>`;

function updateSensors(s) {
  const hw = s.hardware || {}, mon = s.monitor, led = (s.probe || {}).led || {}, inf = s.info || {};
  const chip = (ic, title, found, name, sub) => `<div class="sn-chip"><span class="sn-ico lg">${ic}</span><div><small class="unc-muted">${title}</small><strong>${name}</strong><small class="unc-muted">${sub}</small></div>${U.pill({ tone: found ? 'ok' : 'bad', text: found ? 'Gefunden' : 'Nicht gefunden' })}</div>`;
  $('sn-top').innerHTML = chip(U.icon('fan'), 'Lüfterchip', !!(mon && mon.base), mon && mon.base ? 'ITE IT8613E' : '–', mon && mon.base ? 'Basisadresse ' + esc(mon.base) : esc((mon && mon.error) || 'Der Dienst läuft ohne -monitor'))
    + chip(U.icon('bulb'), 'LED-Controller', !!led.chip_id, led.chip_id ? 'I²C-Controller' : '–', led.chip_id ? `Kennung ${esc(led.chip_id)} · Adresse ${esc(led.addr)}${led.bus ? ' · ' + esc(led.bus) : ''}` : 'nicht gelesen')
    + `<div class="sn-chip"><span class="sn-ico lg">${U.icon('board')}</span><div><small class="unc-muted">Modell</small><strong>${esc(s.model || 'unbekannt')}</strong><small class="unc-muted">${esc([inf.bios && 'BIOS ' + inf.bios, inf.bios_date].filter(Boolean).join(' · '))}</small><small class="unc-muted">${esc([shortCpu(hw.cpu), hw.threads && hw.threads + ' Threads'].filter(Boolean).join(' · '))}</small></div></div>`;
  $('sn-cpu').innerHTML = snRow(U.icon('chip'), 'CPU', esc(hw.cpu_chip || 'coretemp'), tempB(s.cpu_c, 'cpu'))
    + (hw.gpu_c != null ? snRow(U.icon('pcie'), 'Grafik (iGPU)', esc(hw.gpu_chip || ''), tempB(hw.gpu_c, 'cpu')) : '')
    + (hw.board_c != null ? snRow(U.icon('board'), 'Mainboard', 'acpitz', tempB(hw.board_c, 'other')) : '');
  const nv = hw.nvme || [];
  $('sn-nvme-card').hidden = !nv.length;
  $('sn-nvme').innerHTML = nv.map((n) => snRow(U.icon('m2'), (n.slot || 'm2').toUpperCase().replace('M2-', 'M.2-'), esc(n.model || n.id),
    (n.readings && n.readings.length ? n.readings : [{ label: 'Temperatur', c: n.temp }]).map((r) => snRead(r.label, r.c, 'nvme')).join(''))).join('');
  $('sn-disks').innerHTML = (hw.bays || []).filter((b) => b.present).map((b) => snRow(U.icon('drives'), 'Schacht ' + b.bay, esc([b.model, b.device && '/dev/' + b.device].filter(Boolean).join(' · ')),
    b.standby ? '<b class="unc-t na">Standby</b>' : tempB(b.temp, 'disk'))).join('') || '<p class="unc-empty">Keine SATA-Laufwerke erkannt.</p>';
  $('sn-disk-note').textContent = 'Die Temperaturen kommen von smartctl; Platten im Standby werden nicht geweckt.';
  const net = hw.net || [];
  $('sn-net').innerHTML = net.map((n) => snRow(U.icon('net'), 'LAN', esc(n.name) + (n.link ? ' · ' + (n.speed_mbit >= 1000 ? String(n.speed_mbit / 1000).replace('.', ',') + ' Gbit/s' : n.speed_mbit + ' Mbit/s') : ' · kein Link'),
    (n.temps || []).map((r) => snRead(r.label, r.c, 'other')).join(''))).join('') || '<p class="unc-empty">Kein Netzwerkanschluss erkannt.</p>';
  const mods = hw.memory || [];
  $('sn-ram').innerHTML = mods.map((m, i) => snRow(U.icon('ram'), 'RAM-Slot ' + (i + 1), m.size_mb ? esc([m.manufacturer, m.part_number].filter(Boolean).join(' · ')) : 'leer',
    m.size_mb ? `<strong>${ramText(m.size_mb)} ${esc(m.type || '')}</strong><span class="sn-read"><small>Takt</small><b class="unc-t">${m.configured_mt || m.speed_mt || '–'} MT/s</b></span>` : '')).join('') || '<p class="unc-empty">Die Speichermodule sind nicht lesbar.</p>';
  const m = s.monitor;
  $('t-mon').tBodies[0].innerHTML = m && m.fans ? m.fans.map((f) => `<tr><td>${f.header}</td><td>${f.rpm || '–'}</td><td>${f.duty_pct == null ? '–' : f.duty_pct + ' %'}</td><td>${f.auto == null ? '–' : f.auto ? 'automatisch' : 'manuell'}</td><td>${f.note ? 'kein PWM-Ausgang bekannt' : f.confirmed ? (f.rpm ? 'Lüfter dreht' : 'kein Lüfter erkannt') : 'im Unraid-Plugin noch unbestätigt'}</td></tr>`).join('') : '';
  $('mon-note').textContent = m ? (m.error || '') : 'Der Lüfterchip wird nur gelesen, wenn der Dienst mit -monitor läuft.';
  const temps = (m && m.temps) || [];
  $('t-temps').innerHTML = temps.length ? '<h3>Chip-Eingänge</h3>' + temps.map((t, i) => `<div class="kv"><span>Eingang ${i + 1}</span><b>${t == null ? '–' : t + ' °C'}</b></div>`).join('') : '';
}

const CH = { x0: 56, x1: 586, y0: 14, y1: 226, t0: 20, t1: 100 };
const chX = (t) => CH.x0 + (Math.min(Math.max(t, CH.t0), CH.t1) - CH.t0) / (CH.t1 - CH.t0) * (CH.x1 - CH.x0);
const chY = (v) => CH.y1 - Math.min(Math.max(v, 0), 100) / 100 * (CH.y1 - CH.y0);
const MODE_TEXT = { bios: 'BIOS: Der Dienst regelt nicht, die Automatik des Chips bleibt am Lüfter.', quiet: 'Leise: zurückhaltend, ab 20 %. Die Kurve ist fest; zum Ändern „Diese Kurve anpassen“.', standard: 'Standard: ausgewogen, ab 25 %. Die Lüfter drehen bei Wärme sofort hoch und danach langsam herunter.', performance: 'Leistung: kühler und lauter, ab 35 %.', full: 'Volle Drehzahl: immer 100 %.', custom: 'Eigene Kurve: ziehe die Punkte im Diagramm oder trage Werte in die Tabelle ein.' };
let dragging = -1;

function renderChart(s) {
  const c = cfg, pts = curveOf(c), custom = c.mode === 'custom';
  const box = $('chart');
  if (!pts) { box.innerHTML = '<p class="unc-empty">Im BIOS-Modus gibt es keine Kurve: die Automatik des Chips regelt.</p>'; $('points').innerHTML = ''; return; }
  let svg = `<svg class="curve${custom ? ' editable' : ''}" viewBox="0 0 620 262" role="img" aria-label="Lüfterkurve"><rect class="cv-bg" x="${CH.x0}" y="${CH.y0}" width="${CH.x1 - CH.x0}" height="${CH.y1 - CH.y0}"/>`;
  for (const v of [0, 25, 50, 75, 100]) svg += `<line class="cv-grid" x1="${CH.x0}" x2="${CH.x1}" y1="${chY(v)}" y2="${chY(v)}"/><text class="cv-tx" x="${CH.x0 - 8}" y="${chY(v) + 4}" text-anchor="end">${v} %</text>`;
  for (const t of [20, 40, 60, 80, 100]) svg += `<text class="cv-tx" x="${chX(t)}" y="${CH.y1 + 18}" text-anchor="middle">${t}°</text>`;
  svg += `<rect class="cv-floor" x="${CH.x0}" y="${chY(c.min_pct)}" width="${CH.x1 - CH.x0}" height="${CH.y1 - chY(c.min_pct)}"/><line class="cv-min" x1="${CH.x0}" x2="${CH.x1}" y1="${chY(c.min_pct)}" y2="${chY(c.min_pct)}"/><text class="cv-warn" x="${CH.x0 + 6}" y="${chY(c.min_pct) + 15}">min ${c.min_pct} %</text>`;
  svg += `<line class="cv-lim" x1="${chX(c.limits.cpu)}" x2="${chX(c.limits.cpu)}" y1="${CH.y0}" y2="${CH.y1}"/><text class="cv-lim-t" x="${chX(c.limits.cpu) - 5}" y="${CH.y0 + 12}" text-anchor="end">alle Lüfter 100 %</text>`;
  const line = [[CH.t0, pts[0][1]], ...pts, [CH.t1, pts[pts.length - 1][1]]];
  svg += `<polyline class="cv-ln" points="${line.map(([t, v]) => chX(t) + ',' + chY(Math.max(v, c.min_pct))).join(' ')}"/>`;
  if (s && s.cpu_c != null) {
    const target = s.fan && s.fan.target_pct != null ? Math.round(s.fan.target_pct) : null, x = chX(s.cpu_c);
    svg += `<line class="cv-now" x1="${x}" x2="${x}" y1="${CH.y0}" y2="${CH.y1}"/>`;
    if (target != null) svg += `<circle class="cv-dot" cx="${x}" cy="${chY(target)}" r="4.5"/><text class="cv-now-t" x="${x + (x > 460 ? -8 : 8)}" y="${chY(target) - 9}" text-anchor="${x > 460 ? 'end' : 'start'}">jetzt ${Math.round(s.cpu_c)}° → ${target} %</text>`;
  }
  svg += pts.map(([t, v], i) => `<circle class="cv-pt${custom ? ' drag' : ''}" data-pt="${i}" cx="${chX(t)}" cy="${chY(v)}" r="${custom ? 7 : 4.5}"/>`).join('');
  box.innerHTML = svg + '</svg>';
  if (custom && dragging < 0) renderPoints(false);
}

function renderPoints(force) {
  const box = $('points');
  if (cfg.mode !== 'custom') { box.innerHTML = ''; return; }
  if (!force && box.dataset.n === String(cfg.points.length) && box.querySelector('input')) { cfg.points.forEach((p, i) => { const t = $('pt-t' + i), v = $('pt-v' + i); if (t && document.activeElement !== t) t.value = p.temp; if (v && document.activeElement !== v) v.value = p.pct; }); return; }
  box.dataset.n = String(cfg.points.length);
  box.innerHTML = `<table class="unc-table pts"><thead><tr><th></th><th>°C</th><th>%</th><th></th></tr></thead><tbody>${cfg.points.map((p, i) => `<tr><td>${i + 1}</td><td><input class="num" id="pt-t${i}" type="number" min="0" max="120" value="${p.temp}" data-ptt="${i}" aria-label="Temperatur Punkt ${i + 1}"></td><td><input class="num" id="pt-v${i}" type="number" min="0" max="100" value="${p.pct}" data-ptv="${i}" aria-label="Drehzahl Punkt ${i + 1}"></td><td>${cfg.points.length > 2 ? `<button type="button" class="unc-btn small" data-ptdel="${i}" aria-label="Punkt ${i + 1} entfernen">Entfernen</button>` : ''}</td></tr>`).join('')}</tbody></table>
    <div class="ctl-row"><button type="button" class="unc-btn small" id="pt-add">Punkt hinzufügen</button></div>`;
}

function dragPoint(e) {
  const svg = $('chart').querySelector('svg');
  if (!svg || dragging < 0) return;
  const r = svg.getBoundingClientRect(), k = 620 / r.width;
  const x = (e.clientX - r.left) * k, y = (e.clientY - r.top) * k, pts = cfg.points, i = dragging;
  const lo = i > 0 ? pts[i - 1].temp + 1 : CH.t0, hi = i < pts.length - 1 ? pts[i + 1].temp - 1 : CH.t1;
  pts[i].temp = Math.min(Math.max(Math.round(CH.t0 + (x - CH.x0) / (CH.x1 - CH.x0) * (CH.t1 - CH.t0)), lo), hi);
  pts[i].pct = Math.min(Math.max(Math.round((CH.y1 - y) / (CH.y1 - CH.y0) * 100), 0), 100);
  setDirty();
  renderChart(status);
  renderPoints(false);
}

function setDirty() { dirty.fan = true; updateSaveBar(); }

function updateSaveBar() {
  const bar = $('savebar');
  bar.hidden = !(dirty.fan && (view === 'fans' || view === 'safety'));
}

function buildFanForm() {
  $('modes').innerHTML = MODES.map(([k, n, i, sub]) => `<button type="button" class="unc-effect ${cfg.mode === k ? 'active' : ''}" data-mode="${k}">${U.icon(i)}<strong>${n}</strong><small>${sub}</small></button>`).join('');
  $('mode-desc').textContent = MODE_TEXT[cfg.mode] || '';
  $('curve-title').textContent = 'Kurve: ' + MODES.find((m) => m[0] === cfg.mode)[1];
  $('customize-wrap').hidden = !['quiet', 'standard', 'performance', 'full'].includes(cfg.mode);
  for (const [id, set, val] of [['minpct', (v) => { cfg.min_pct = v; renderChart(status); }, cfg.min_pct], ['limcpu', (v) => { cfg.limits.cpu = v; renderChart(status); }, cfg.limits.cpu], ['limdisk', (v) => { cfg.limits.disk = v; }, cfg.limits.disk]]) {
    const r = $(id); r.value = val; bindRange(r, 'fan', set);
  }
  renderChart(status);
  renderPoints(true);
  updateSaveBar();
}

function bindRange(r, group, set) {
  const out = $(r.id + '-value'), unit = out.textContent.replace(/^[\d.]+\s*/, '');
  fill(r); out.textContent = r.value + ' ' + unit;
  r.oninput = () => { set(+r.value); fill(r); out.textContent = r.value + ' ' + unit; dirty[group] = true; updateSaveBar(); };
}

function updateFans(s) {
  const c = s.control;
  $('ctl-on').closest('.unc-switch-row').hidden = !c;
  $('ctl-na').hidden = !!c;
  if (c) {
    $('ctl-on').checked = !!s.config.control;
    $('ctl-state').textContent = c.error ? 'Fehler: ' + c.error : c.stalled ? 'Lüfter steht: der Chip regelt wieder selbst' : c.active ? `Regelt: Ziel ${c.target_pct} %, eingestellt ${c.applied_pct} %` : c.enabled ? 'An, wartet (Modus BIOS gibt den Lüfter an den Chip zurück)' : 'Aus: die Automatik des Chips regelt';
  }
  $('fan-tiles').innerHTML = fanTiles(s);
  const hot = (s.disks || []).reduce((m, d) => (d.temp_c != null && (m == null || d.temp_c > m) ? d.temp_c : m), null);
  const safe = (id, now, limit) => {
    const gap = now == null ? null : Math.round(limit - now);
    $('safe-' + id + '-now').textContent = now == null ? 'gerade nicht lesbar' : `jetzt ${Math.round(now)} °C · ${gap > 0 ? gap + ' °C Reserve' : 'Grenze erreicht'}`;
    $('safe-' + id + '-bar').innerHTML = U.meter(now == null ? 0 : Math.min(100, Math.round(now * 100 / limit)), gap != null && gap <= 5 ? 'bad' : gap != null && gap <= 10 ? 'warn' : '');
  };
  safe('cpu', s.cpu_c, cfg.limits.cpu); safe('disk', hot, cfg.limits.disk);
  $('whytext').textContent = s.fan.target_pct == null ? 'BIOS-Modus: der Dienst regelt nicht.' : `Die Kurve gibt ${Math.round(s.fan.target_pct)} % vor: ${REASONS[s.fan.reason] || s.fan.reason}.`;
  if (!dirty.fan) { if (!built.fan || JSON.stringify(cfg) !== built.fan) { built.fan = JSON.stringify(cfg); buildFanForm(); } else renderChart(s); } else renderChart(s);
}

const hexOk = (v) => /^#[0-9a-fA-F]{6}$/.test(v);
const ledOf = (k) => cfg.led.manual[k] || (cfg.led.manual[k] = { color: LED_DEFAULT[k], effect: 'static' });
const bayNames = () => LEDS.filter(([k]) => k.startsWith('disk'));

function colorRow(label, keys, icon) {
  const first = ledOf(keys[0]);
  return `<div class="led-row"><span class="led-name"><span class="led-dot" style="--c:${first.color}"></span>${icon || ''}${label}</span>
    <span class="led-color"><input type="color" data-colors="${keys.join(',')}" value="${first.color}" aria-label="Farbe ${esc(label)}"><input type="text" class="led-hex" data-hex="${keys.join(',')}" value="${first.color.toUpperCase()}" maxlength="7" spellcheck="false" aria-label="Farbwert ${esc(label)}"></span>
    <button type="button" class="unc-btn is-icon" data-reset="${keys.join(',')}" title="Auf Standard zurücksetzen" aria-label="${esc(label)} auf Standard zurücksetzen"><span class="unc-ico">${U.icon('reset')}</span></button></div>`;
}

const speedCfg = () => { const l = cfg.led; l.speed = l.speed || { enabled: false, colors: {} }; l.speed.colors = l.speed.colors || {}; return l.speed; };
const speedColor = (step) => { const c = speedCfg().colors[step]; return hexOk(c || '') ? c.toLowerCase() : SPEED_DEFAULT[step]; };
const linkSpeed = () => ((status && status.hardware && status.hardware.net) || []).reduce((m, n) => (n.link && n.speed_mbit > m ? n.speed_mbit : m), 0);
const speedStep = (mbit) => SPEEDS.reduce((st, [v]) => (mbit >= v ? v : st), SPEEDS[0][0]);
const speedName = (mbit) => (mbit >= 1000 ? String(mbit / 1000).replace('.', ',') + ' Gbit/s' : mbit + ' Mbit/s');

function speedFields() {
  const shown = SPEED_SHOWN[status.model] || SPEEDS.map(([v]) => v);
  return SPEEDS.filter(([step]) => shown.includes(step)).map(([step, name]) => `<div class="led-speed"><span>Farbe bei ${name}</span><span class="led-color"><input type="color" data-speed="${step}" value="${speedColor(step)}" aria-label="Farbe bei ${name}"><input type="text" class="led-hex" data-speedhex="${step}" value="${speedColor(step).toUpperCase()}" maxlength="7" spellcheck="false" aria-label="Farbwert bei ${name}"></span></div>`).join('');
}

function effectTiles(keys, id) {
  const cur = ledOf(keys[0]).effect;
  const same = keys.every((k) => ledOf(k).effect === cur);
  $(id).innerHTML = EFFECTS.map(([e, n, i, sub]) => `<button type="button" class="unc-effect ${same && cur === e ? 'active' : ''}" data-fx="${e}" data-keys="${keys.join(',')}" aria-pressed="${same && cur === e}">${U.icon(i)}<strong>${n}</strong><small>${sub}</small></button>`).join('');
}

function buildLedForm() {
  const l = cfg.led, manual = l.mode === 'manual';
  $('led-mode').value = l.mode;
  $('led-mode-hint').textContent = manual ? 'Jede LED zeigt genau das, was du unten einstellst.' : 'Laufwerks- und Netzwerk-LED zeigen den Status. Farbe der Normalzustände und Helligkeit stellst du weiter selbst ein; Warnungen behalten ihre Farben.';
  $('led-sys').innerHTML = colorRow('Power-LED', ['power']) + colorRow('Netzwerk-LED', ['netdev']);
  const lb = $('led-bright'); lb.value = l.brightness; bindRange(lb, 'led', (v) => { l.brightness = v; paintPreview(); });
  const sp = speedCfg();
  $('speed-on').checked = sp.enabled;
  $('led-speeds').hidden = $('led-speed-rest').hidden = !sp.enabled;
  $('led-speeds').innerHTML = speedFields();
  effectTiles(manual ? ['power', 'netdev'] : ['power'], 'fx-sys');
  $('fx-sys-title').textContent = manual ? 'Effekt für Power- und Netzwerk-LED' : 'Effekt für die Power-LED';
  const bays = bayNames().map(([k]) => k);
  $('led-drives').innerHTML = colorRow('Alle Schächte', bays, `<span class="unc-ico">${U.icon('drives')}</span>`);
  $('led-bays').innerHTML = bayNames().map(([k, n]) => colorRow(n, [k])).join('');
  $('led-drive-note').innerHTML = manual ? 'Die Laufwerks-LEDs sind von Hand eingestellt. <button type="button" class="led-link" data-mode-go="status">Laufwerksstatus anzeigen</button>'
    : 'Die Laufwerks-LEDs folgen dem Laufwerksstatus: grün, gelb ab 45 °C, rot ab der Platten-Grenze, gedimmt im Standby, aus ohne Platte. Hier stellst du die Farbe des Normalzustands ein. <button type="button" class="led-link" data-mode-go="manual">Manuell einstellen</button>';
  $('fx-drv-wrap').hidden = !manual;
  if (manual) effectTiles(bays, 'fx-drv');
  const n = l.night;
  $('night-on').checked = n.enabled;
  const hours = Array.from({ length: 24 }, (_, h) => `<option value="${h}">${String(h).padStart(2, '0')}:00</option>`).join('');
  $('night-from').innerHTML = hours; $('night-to').innerHTML = hours;
  $('night-from').value = n.from; $('night-to').value = n.to;
  $('night-action').value = n.brightness === 0 ? 'off' : 'dim';
  const nb = $('night-b'); nb.value = n.brightness || 10; bindRange(nb, 'led', (v) => (n.brightness = v));
  $('night-b').closest('.unc-range').hidden = $('night-b-label').hidden = n.brightness === 0;
  paintPreview();
}

// What the LEDs would show with the settings on the page, the same rules as the service (internal/led).
function previewLooks() {
  const l = cfg.led, manual = l.mode === 'manual', out = {};
  const hw = status.hardware || { bays: [], net: [] };
  const link = (hw.net || []).length ? (hw.net || []).some((n) => n.link) : null;
  for (const [k] of LEDS) {
    const m = ledOf(k);
    if (manual) { out[k] = m.effect === 'off' ? 'off' : m.color + ' ' + m.effect; continue; }
    if (k === 'power') { out[k] = m.effect === 'off' ? 'off' : m.color + ' ' + (m.effect === 'breath' || m.effect === 'blink' ? m.effect : 'static'); continue; }
    if (k === 'netdev') {
      const sp = speedCfg(), mbit = linkSpeed();
      out[k] = link === false ? '#d9352b static' : sp.enabled && mbit > 0 ? speedColor(speedStep(mbit)) + ' static' : m.color + ' static';
      continue;
    }
    const bay = (hw.bays || []).find((b) => 'disk' + b.bay === k);
    const hot = (status.config && status.config.limits && status.config.limits.disk) || 55;
    out[k] = !bay || !bay.present ? 'off' : bay.temp != null && bay.temp >= hot ? '#d9352b static' : bay.temp != null && bay.temp >= 45 ? '#e0a000 static' : m.color + ' static';
  }
  return out;
}

function paintPreview() {
  if (!status || !cfg) return;
  const hw = status.hardware;
  const el = $('led-hero');
  if (hw && hw.bays.length) {
    const key = JSON.stringify(hw);
    if (built.ledhero !== key) { built.ledhero = key; el.innerHTML = U.frontHtml(hw); }
    paintLedsOn(el, previewLooks());
  } else { el.innerHTML = '<p class="unc-empty">Für dieses Gerät gibt es keine Gehäuseansicht.</p>'; built.ledhero = ''; }
  const note = $('led-night-note'), n = cfg.led.night;
  note.hidden = !n.enabled;
  note.textContent = n.enabled ? `Nachtmodus: von ${String(n.from).padStart(2, '0')}:00 bis ${String(n.to).padStart(2, '0')}:00 ${n.brightness === 0 ? 'aus' : 'auf ' + n.brightness + ' % gedimmt'}. Die Vorschau zeigt den Tag.` : '';
}

function updateLeds(s) {
  const st = s.led;
  $('led-on').closest('.unc-switch-row').hidden = !st;
  $('led-na').hidden = !!st;
  $('led-body').hidden = !st;
  if (!st) return;
  $('led-on').checked = !!s.config.led.enabled;
  $('led-state').textContent = st.error ? 'Fehler: ' + st.error : st.enabled ? (st.night ? 'An, Nachtmodus aktiv' : 'An') : 'Aus: die LEDs behalten ihren letzten Zustand';
  $('night-state').textContent = cfg.led.night.enabled ? (st.night ? 'Es ist Nacht, die LEDs sind gedimmt oder aus.' : 'Tag: die LEDs zeigen ihren normalen Zustand.') : 'Aus: die LEDs bleiben rund um die Uhr gleich.';
  const now = $('led-speed-now'), mbit = linkSpeed();
  now.hidden = !speedCfg().enabled;
  now.textContent = mbit ? `Aktuelle Verbindung: ${speedName(mbit)}.` : 'Die Verbindungsgeschwindigkeit ist gerade nicht lesbar.';
  if (!dirty.led && built.led !== JSON.stringify(cfg.led)) { built.led = JSON.stringify(cfg.led); buildLedForm(); }
  else paintPreview();
}

const LEGEND = [['#2e9d4f', 'Grün', 'Platte läuft, Temperatur in Ordnung (die Farbe stellst du unter LED-Übersicht ein)'], ['#e0a000', 'Gelb', 'Platte ab 45 °C'], ['#d9352b', 'Rot', 'Platte an oder über der Platten-Grenze'],
  ['#2e9d4f66', 'Gedimmt', 'Platte im Standby'], ['#3d444c', 'Aus', 'kein Laufwerk im Schacht']];

function updateDrives(s) {
  const hw = s.hardware, st = s.led;
  const bays = (hw && hw.bays) || [];
  $('bay-limit').textContent = (s.config.limits && s.config.limits.disk) || 55;
  $('bay-legend').innerHTML = LEGEND.map(([c, n, t]) => `<div class="legend-row"><i style="background:${c}"></i><b>${n}</b><span>${t}</span></div>`).join('');
  const ident = (st && st.identify) || {};
  const canId = !!(st && st.enabled);
  const key = JSON.stringify([bays, ident, canId, st && st.looks]);
  if (built.drives === key) return;
  built.drives = key;
  $('bay-hint').hidden = !bays.length;
  if (!bays.length) { $('bay-list').innerHTML = '<p class="unc-empty">Keine Schächte erkannt.</p>'; return; }
  $('bay-list').innerHTML = bays.map((b) => {
    const led = 'disk' + b.bay, look = (st && st.looks && st.looks[led]) || '', color = look.startsWith('#') ? look.split(' ')[0] : '#3d444c';
    const left = ident[led];
    const state = !b.present ? U.pill({ text: 'leer' }) : b.standby ? U.pill({ text: 'Standby' }) : b.temp == null ? U.pill({ text: 'läuft' })
      : b.temp >= ((s.config.limits && s.config.limits.disk) || 55) ? U.pill({ tone: 'bad', text: Math.round(b.temp) + ' °C, zu heiß' }) : b.temp >= 45 ? U.pill({ tone: 'warn', text: Math.round(b.temp) + ' °C, warm' }) : U.pill({ tone: 'ok', text: Math.round(b.temp) + ' °C' });
    const size = b.size_bytes ? (b.size_bytes >= 1e12 ? Math.round(b.size_bytes / 1e12) + ' TB' : Math.round(b.size_bytes / 1e9) + ' GB') : '';
    const btn = st && look !== undefined && st.looks && led in st.looks
      ? (left ? U.btn({ label: `Stopp (${left} s)`, ico: 'check', attrs: `data-ident="${led}" data-on="0"` }) : U.btn({ label: 'Identifizieren', ico: 'bulb', attrs: `data-ident="${led}" data-on="1"${canId ? '' : ' disabled title="Schalte erst die LED-Steuerung ein"'}` }))
      : '';
    return `<div class="bay-row"><b class="d-bay">${String(b.bay).padStart(2, '0')}</b>
      <span class="bay-disk">${b.present ? `<strong>${esc(b.model || '–')}</strong><small class="unc-muted">${esc([b.device && '/dev/' + b.device, b.ata_port && 'ata' + b.ata_port, size, b.hdd ? 'HDD' : 'SSD'].filter(Boolean).join(' · '))}</small>` : '<span class="unc-muted">kein Laufwerk erkannt</span>'}</span>
      <span class="bay-state">${state}</span>
      <span class="bay-led"><i class="led-dot${left ? ' fx-blink' : ''}" style="--c:${color}"></i><small class="unc-muted">${esc(look || 'LED aus oder nicht gesteuert')}</small></span>
      <span class="bay-act">${btn}</span></div>`;
  }).join('');
  if (!canId) $('bay-list').insertAdjacentHTML('beforeend', '<p class="unc-muted led-small">„Identifizieren“ geht nur, wenn die LED-Steuerung eingeschaltet ist (LED-Übersicht).</p>');
}

// ---------- history ----------
let histRange = '1h', histAt = 0;
const DRIVER = { cpu: ['CPU', '#a78bfa'], disk: ['Platten', '#3b82f6'], emergency: ['Notfall', '#ef4444'] };
const hh = (t) => new Date(t * 1000).toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' });

async function loadHistory() {
  histAt = Date.now();
  let r;
  try { r = await (await fetch('api/history?range=' + histRange)).json(); } catch (e) { return; }
  renderHistory(r);
}

function renderHistory(r) {
  const smp = r.samples || [];
  $('hist-note').textContent = 'Nur im Speicher des Dienstes: es wird nichts auf die Platte geschrieben und der Verlauf beginnt beim Neustart des Dienstes neu.' + (r.since ? ' Aufzeichnung seit ' + new Date(r.since * 1000).toLocaleString('de-DE', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' }) + '.' : '');
  document.querySelectorAll('#hist-range [data-range]').forEach((b) => b.classList.toggle('primary', b.dataset.range === histRange));
  if (smp.length < 2) { $('hist-charts').innerHTML = '<p class="unc-empty">Noch zu wenige Messwerte. Der Dienst misst alle 10 Sekunden.</p>'; $('hist-driver').innerHTML = ''; $('hist-now').textContent = ''; $('hist-rows').innerHTML = ''; return; }
  const last = smp[smp.length - 1];
  $('hist-now').textContent = `Jetzt ${last.duty == null ? '–' : last.duty + ' %'} · ${last.rpm == null ? '–' : last.rpm + ' U/min'}${last.driver && DRIVER[last.driver] ? ' · gesteuert von ' + DRIVER[last.driver][0] + ' ' + Math.round(last.driver === 'disk' ? last.disk : last.cpu) + ' °C' : ''}`;
  const W = 1000, X0 = 52, X1 = 990, t0 = smp[0].t, t1 = smp[smp.length - 1].t, X = (t) => X0 + (t - t0) / Math.max(1, t1 - t0) * (X1 - X0);
  // who drives the curve, as segments
  let seg = '', start = 0;
  for (let i = 1; i <= smp.length; i++) {
    if (i === smp.length || smp[i].driver !== smp[start].driver) {
      const d = DRIVER[smp[start].driver];
      if (d) seg += `<g><rect x="${X(smp[start].t)}" y="0" width="${Math.max(2, X(smp[Math.min(i, smp.length - 1)].t) - X(smp[start].t))}" height="18" rx="3" fill="${d[1]}"/><text x="${(X(smp[start].t) + X(smp[Math.min(i, smp.length - 1)].t)) / 2}" y="13" text-anchor="middle" class="hist-seg">${d[0]}</text></g>`;
      start = i;
    }
  }
  $('hist-driver').innerHTML = `<svg viewBox="0 0 ${W} 20" class="hist-svg" role="img" aria-label="Gesteuert von">${seg}</svg>`;
  const ticks = histRange === '1h' ? 600 : 4 * 3600, tickList = [];
  for (let t = Math.ceil(t0 / ticks) * ticks; t <= t1; t += ticks) tickList.push(t);
  const panel = (y0, h, title, vals, lines, opt) => {
    const nums = lines.flatMap((l) => smp.map((x) => x[l.k])).filter((v) => v != null);
    const lo = opt.min != null ? opt.min : Math.floor(Math.min(...nums, opt.floor == null ? Infinity : opt.floor) / 10) * 10;
    const hi = opt.max != null ? opt.max : Math.max(Math.ceil(Math.max(...nums, 0) / 10) * 10, lo + 10);
    const Y = (v) => y0 + h - (v - lo) / (hi - lo) * h;
    let g = `<text x="${X0}" y="${y0 - 6}" class="hist-ax" text-anchor="start">${title}</text>`;
    for (const v of [lo, (lo + hi) / 2, hi]) g += `<line x1="${X0}" x2="${X1}" y1="${Y(v)}" y2="${Y(v)}" class="hist-grid"/><text x="${X0 - 8}" y="${Y(v) + 4}" text-anchor="end" class="hist-ax">${Math.round(v)}</text>`;
    for (const t of tickList) g += `<line x1="${X(t)}" x2="${X(t)}" y1="${y0}" y2="${y0 + h}" class="hist-grid v"/>`;
    for (const l of lines) {
      const pts = smp.filter((x) => x[l.k] != null).map((x) => X(x.t).toFixed(1) + ',' + Y(x[l.k]).toFixed(1));
      if (pts.length < 2) continue;
      if (l.area) g += `<polygon points="${X0},${y0 + h} ${pts.join(' ')} ${X1},${y0 + h}" fill="${l.c}" opacity=".18"/>`;
      g += `<polyline points="${pts.join(' ')}" fill="none" stroke="${l.c}" stroke-width="${l.w || 1.6}"${l.soft ? ' opacity=".45"' : ''}${l.dash ? ' stroke-dasharray="5 4"' : ''}/>`;
    }
    return g;
  };
  const driven = smp.map((x) => Object.assign({}, x, { drv: x.driver === 'disk' ? x.disk : x.cpu }));
  smp.forEach((x, i) => { x.drv = driven[i].drv; });
  let svg = `<svg viewBox="0 0 ${W} 372" class="hist-svg" role="img" aria-label="Verlauf von Drehzahl und Temperatur">`;
  svg += panel(20, 78, 'Drehzahl %', null, [{ k: 'duty', c: '#3b82f6', area: true, w: 1.8 }], { min: 0, max: 100 });
  svg += panel(130, 70, 'U/min', null, [{ k: 'rpm', c: '#c7ced6', w: 1.4 }], { min: 0 });
  svg += panel(240, 84, 'Temperatur °C', null, [{ k: 'drv', c: '#8b95a1', w: 5, soft: true }, { k: 'cpu', c: '#a78bfa', w: 1.8 }, { k: 'disk', c: '#3b82f6', w: 1.8 }], { floor: 30 });
  for (const t of tickList) svg += `<text x="${X(t)}" y="348" text-anchor="middle" class="hist-ax">${histRange === '1h' ? hh(t) : (new Date(t * 1000).getHours() + ':00')}</text>`;
  $('hist-charts').innerHTML = svg + '</svg>';
  $('hist-rows').innerHTML = smp.slice(-80).reverse().map((x) => `<tr><td>${hh(x.t)}</td><td>${x.duty == null ? '–' : x.duty}</td><td>${x.rpm == null ? '–' : x.rpm}</td><td>${x.cpu == null ? '–' : Math.round(x.cpu)}</td><td>${x.disk == null ? '–' : Math.round(x.disk)}</td><td>${x.driver && DRIVER[x.driver] ? DRIVER[x.driver][0] : '–'}</td></tr>`).join('');
}
// ---------- feedback ----------
const FB_ITEMS = [['leds', 'LEDs: Farben und Effekte funktionieren, bei „Identifizieren“ blinkt der richtige Schacht'], ['fan', 'Lüftersteuerung: Modi und Kurven funktionieren, die Lüfter reagieren'], ['case', 'Gehäuseansicht: Vorderseite, Rückseite und Innenraum sehen aus wie mein Gerät'], ['sensors', 'Sensoren: Temperaturen und die Kachel im Dashboard zeigen die richtigen Werte']];
const FB_ANS = [['ok', 'Funktioniert'], ['bad', 'Funktioniert nicht'], ['none', 'Nicht probiert']];
const fb = { ans: Object.fromEntries(FB_ITEMS.map(([k]) => [k, 'none'])), summary: '' };

// What the check says without anything that identifies the box: no serials, addresses, host names or drive names.
function fbSummary(s) {
  const p = s.probe || {}, led = p.led || {}, sio = p.superio || {}, mon = s.monitor, inf = s.info || {}, hw = s.hardware || {};
  const yes = (b) => (b ? 'ja' : 'nein');
  return [
    `Modell: ${s.model || 'unbekannt'}`, `Dienst: ${s.version || 'unbekannt'}`, `Plattform: ${s.platform || '-'} ${inf.product_version || ''}`.trim(), `Betriebssystem: ${inf.os || '-'}`, `Kernel: ${inf.kernel || '-'}`, `BIOS: ${[inf.bios, inf.bios_date].filter(Boolean).join(' ') || '-'}`,
    `Lüfterchip: ${mon && mon.base ? 'IT8613E gelesen' : 'nicht gelesen'}`, `Super-I/O: ${sio.checked ? (sio.chip_id || sio.error || 'nicht gelesen') : 'nicht geprüft'}`,
    `LED-Controller: ${led.chip_id ? 'Kennung ' + led.chip_id + (led.match ? ' (passt)' : '') + ' bei ' + led.addr : 'nicht gelesen'}`,
    `i2c-dev: ${yes(s.leds && s.leds.i2c_dev_module)}, I2C-Busse: ${(s.leds && s.leds.i2c_buses || []).length}`,
    `LED-Steuerung: ${s.led ? (s.led.enabled ? 'an' : 'aus') : 'nicht verfügbar'}`, `Lüfterregler: ${s.control ? (s.control.active ? 'regelt' : s.config.control ? 'an, wartet' : 'aus') : 'nicht verfügbar'}`,
    `Schächte: ${(hw.bays || []).filter((b) => b.present).map((b) => b.bay + (b.ata_port ? '=ata' + b.ata_port : '')).join(', ') || 'keine'}`,
    `Sensoren: CPU ${s.cpu_c != null ? 'ja' : 'nein'}, Mainboard ${yes(hw.board_c != null)}, Grafik ${yes(hw.gpu_c != null)}, SSDs ${(hw.nvme || []).length}, Netzwerkkarten-Sensor ${yes((hw.net || []).some((n) => n.temp_c != null))}`,
    `Speichermodule: ${(hw.memory || []).filter((m) => m.size_mb > 0).length}`,
  ].join('\n');
}

function buildFeedback() {
  $('fb-items').innerHTML = FB_ITEMS.map(([k, t]) => `<div class="fb-item"><span>${t}</span><span class="fb-seg">${FB_ANS.map(([a, n]) => `<button type="button" class="unc-btn small${fb.ans[k] === a ? ' primary' : ''}" data-fb="${k}" data-a="${a}" aria-pressed="${fb.ans[k] === a}">${n}</button>`).join('')}</span></div>`).join('');
  updateFeedbackLink();
}

function updateFeedbackLink() {
  if (!status) return;
  const lines = FB_ITEMS.map(([k, t]) => `- ${t.split(':')[0]}: ${{ ok: 'funktioniert', bad: 'funktioniert nicht', none: 'nicht probiert' }[fb.ans[k]]}`);
  const body = `**Modell:** ${status.model || 'unbekannt'}\n**Dienst:** ${status.version || '-'}\n**Proxmox:** ${(status.info && status.info.product_version) || '-'} (${status.platform || '-'})\n**Kernel:** ${(status.info && status.info.kernel) || '-'}\n\n## Antworten\n${lines.join('\n')}\n\n## Kommentar\n${$('fb-comment').value || '-'}\n\n## Prüfung\n\`\`\`\n${fb.summary || fbSummary(status)}\n\`\`\`\n`;
  $('fb-issue').href = 'https://github.com/alexanderschubert/ugreen-nas-control-proxmox/issues/new?title=' + encodeURIComponent('Rückmeldung: ' + (status.model || 'Gerät')) + '&body=' + encodeURIComponent(body);
}

// ---------- updates and channel ----------
let updTimer = null, updLast = null;
const ago = (iso) => { const s = (Date.now() - new Date(iso).getTime()) / 1000; return s < 3600 ? Math.max(1, Math.round(s / 60)) + ' min' : s < 172800 ? Math.round(s / 3600) + ' h' : Math.round(s / 86400) + ' Tagen'; };
// The same order as internal/update: X.Y.Z~dev before X.Y.Z, X.Y.Z+next.N after it and before the next X.Y.Z.
function verCmp(a, b) {
  const p = (v) => { const m = /^(\d+)\.(\d+)\.(\d+)(.*)$/.exec(v || ''); return m ? [+m[1], +m[2], +m[3], m[4].startsWith('~') ? -1 : m[4].startsWith('+next.') ? 1 : 0, m[4].startsWith('+next.') ? +m[4].slice(6) : 0] : null; };
  const x = p(a), y = p(b);
  if (!x || !y) return 0;
  for (let i = 0; i < 5; i++) if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1;
  return 0;
}
const CH_PILL = { stable: ['ok', 'Stable'], next: ['violet', 'Testkanal (next)'], '': ['plain', 'Lokaler Build'] };

const UPD_STEPS = [['downloading', 'Herunterladen'], ['verifying', 'Prüfen'], ['installing', 'Installieren'], ['restarting', 'Neustart']];
const updRun = () => { try { return JSON.parse(sessionStorage.getItem('ugreen-upd') || 'null'); } catch (e) { return null; } };
const mb = (n) => (n / 1048576).toFixed(1).replace('.', ',') + ' MB';

async function loadUpdate() {
  let st;
  try { st = await (await fetch('api/update')).json(); } catch (e) {
    // the service is restarting: say so and ask again
    if (updRun()) { $('upd-body').innerHTML = stepper('restarting', null) + '<p class="unc-note">Der Dienst startet neu. Die Seite wartet, bis er wieder antwortet …</p>'; clearTimeout(updTimer); updTimer = setTimeout(loadUpdate, 1500); }
    return;
  }
  renderUpdate(st);
  clearTimeout(updTimer);
  if (st.busy || updRun()) updTimer = setTimeout(loadUpdate, st.busy === 'downloading' ? 700 : 1500);
}

// The four steps of an update, the finished ones ticked, the running one with a bar: the download with its percentage, the rest running.
function stepper(busy, st) {
  const at = UPD_STEPS.findIndex(([k]) => k === busy);
  const items = UPD_STEPS.map(([k, n], i) => `<li class="${i < at ? 'done' : i === at ? 'now' : ''}"><span class="upd-dot">${i < at ? '✓' : i + 1}</span>${n}</li>`).join('');
  let bar;
  if (busy === 'downloading' && st && st.total) { const pct = Math.min(100, Math.round(st.done * 100 / st.total)); bar = `<div class="upd-bar"><span style="width:${pct}%"></span></div><p class="unc-muted upd-small">${pct} % · ${mb(st.done)} von ${mb(st.total)}</p>`; }
  else bar = '<div class="upd-bar indet"><span></span></div>';
  const text = { downloading: 'Lade das Paket herunter …', verifying: 'Prüfe Prüfsumme und Paketdaten …', installing: 'Installiere das Paket …', restarting: 'Starte den Dienst neu. Die Seite lädt danach von selbst neu …' }[busy] || '';
  return `<ol class="upd-steps">${items}</ol>${bar}<p class="upd-small">${text}</p>`;
}

function renderUpdate(st) {
  const box = $('upd-body');
  if (!st.flavor) { box.innerHTML = '<p class="unc-muted">Für diese Installation gibt es keine Aktualisierung aus der Oberfläche (weder Backup Server noch Proxmox VE erkannt).</p>'; return; }
  const run = updRun();
  if (run && !st.busy) {
    // done when the target runs or a newer build (the test channel moves on); without a known target: when the version changed
    if (run.to ? verCmp(st.version, run.to) >= 0 : st.version !== run.from) {
      sessionStorage.removeItem('ugreen-upd'); sessionStorage.setItem('ugreen-upd-done', JSON.stringify({ v: st.version, at: Date.now() }));
      box.innerHTML = stepper('done', null).replace('<div class="upd-bar indet"><span></span></div>', '') + `<p class="unc-note is-ok">✓ Aktualisierung abgeschlossen: Version ${esc(st.version)} läuft. Die Seite lädt neu …</p>`;
      setTimeout(() => location.reload(), 2500); return;
    }
    if (Date.now() - run.at > 25000) { sessionStorage.removeItem('ugreen-upd'); st.failed = st.failed || `Die Version hat sich nicht geändert: erwartet ${run.to}, installiert ${st.version}` + (st.last_result && st.last_result !== 'ok' ? ' (' + st.last_result + ')' : '') + '. Das Journal zeigt den Grund: journalctl -u ugreen-nas-update'; }
  }
  updLast = st;
  const doneNote = (() => { try { const d = JSON.parse(sessionStorage.getItem('ugreen-upd-done') || 'null'); return d && d.v === st.version && Date.now() - d.at < 180000 ? d : null; } catch (e) { return null; } })();
  const rel = (r, what) => (r ? `<div class="kv"><span>${what}</span><b>${esc(r.version)} <small class="unc-muted">vor ${ago(r.published)}</small></b></div>` : `<div class="kv"><span>${what}</span><b class="unc-muted">nicht gefunden</b></div>`);
  const ch = st.channel || '';
  const btn = (label, attrs, primary) => `<button type="button" class="unc-btn${primary ? ' primary' : ''}" ${attrs}${st.busy || !st.enabled ? ' disabled' : ''}>${label}</button>`;
  const can = (r) => !!r;
  let acts = `<button type="button" class="unc-btn" data-upd="check"${st.busy ? ' disabled' : ''}>Nach Updates suchen</button>`;
  if (ch !== 'next' && can(st.stable)) acts += btn(st.update_available && ch === 'stable' ? `Auf ${esc(st.stable.version)} aktualisieren` : ch === 'stable' ? 'Stable neu installieren' : `Zu stable ${esc(st.stable.version)} wechseln`, 'data-upd="switch" data-ch="stable"', st.update_available);
  const older = st.stable && verCmp(st.stable.version, st.version) < 0;
  if (ch === 'next' && can(st.stable)) acts += btn('Zurück zu stable ' + esc(st.stable.version), `data-upd="switch" data-ch="stable" data-older="${older ? 1 : 0}" data-v="${esc(st.stable.version)}" data-now="${esc(st.version)}"`, !older);
  if (ch === 'next' && can(st.next) && st.update_available) acts += btn('Auf ' + esc(st.next.version) + ' aktualisieren', 'data-upd="switch" data-ch="next"', true);
  if (ch !== 'next' && can(st.next)) acts += btn('Zu next wechseln', 'data-upd="switch" data-ch="next"', false);
  box.innerHTML = `<div class="kv"><span>Installierte Version</span><b>${esc(st.version)} ${U.pill({ tone: CH_PILL[ch][0], text: CH_PILL[ch][1] })}${st.update_available ? ' ' + U.pill({ tone: 'warn', text: 'Update verfügbar' }) : ''}</b></div>` +
    rel(st.stable, 'Neueste stabile Version') + rel(st.next, 'Neuester Testkanal-Build') +
    (st.checked_at ? `<p class="unc-muted upd-small">Zuletzt geprüft: ${new Date(st.checked_at * 1000).toLocaleString('de-DE', { hour: '2-digit', minute: '2-digit', day: '2-digit', month: '2-digit' })}</p>` : '') +
    (st.error ? `<p class="unc-note is-warn">GitHub ist nicht erreichbar oder liefert nichts: ${esc(st.error)}</p>` : '') +
    (st.failed ? `<p class="unc-note is-warn">Die Aktualisierung ist fehlgeschlagen: ${esc(st.failed)}</p>` : '') +
    (st.last_result && st.last_result !== 'ok' ? `<p class="unc-note is-warn">Die letzte Installation meldete: ${esc(st.last_result)}</p>` : '') +
    (doneNote ? `<p class="unc-note is-ok">✓ Aktualisierung abgeschlossen: Version ${esc(st.version)} läuft.</p>` : '') +
    (!st.enabled ? '<p class="unc-note">Der Wechsel aus der Oberfläche ist aus. Er braucht die Proxmox-Anmeldung (-auth) und den Schalter -update on; angemeldet ist nur root@pam berechtigt.</p>' : '') +
    (st.busy ? stepper(st.busy, st) : `<div class="ctl-row">${acts}</div>`) +
    (st.busy ? '' : (ch === 'next' && st.stable && verCmp(st.stable.version, st.version) < 0 ? `<p class="unc-note is-warn">Die neueste stabile Version ${esc(st.stable.version)} ist älter als dein Testkanal-Build: „Zurück zu stable“ spielt eine ältere Version ein, ohne die neueren Seiten.</p>` : '') + (ch === 'next' ? '<p class="unc-note is-warn">Du bist im Testkanal: der neueste Stand von „next“, nicht für den Dauerbetrieb. Deine Einstellungen bleiben erhalten, „Zurück zu stable“ geht jederzeit.</p>' : '<p class="unc-muted upd-small">Stable sind die Releases auf GitHub. Der Testkanal liefert den neuesten Stand von „next“, bevor er veröffentlicht ist; die Einstellungen bleiben beim Wechsel erhalten.</p>'));
}

const MODEL_STATUS = {
  DXP2800: [
    ['LEDs', 'reported', 'Auf dem DXP2800 unter Proxmox Backup Server 4.2 vom Maintainer bedient und für gut befunden. Einzelheiten wie die Reihenfolge der Schächte sind noch offen.'],
    ['Lüftersteuerung', 'untested', 'Drehzahl lesen und der Einzeltest sind bestätigt. Der Regler selbst lief auf dem Gerät noch nicht; er bleibt aus, bis du ihn einschaltest.'],
    ['Gehäuseansicht', 'reported', 'Seite und Zeichnungen laufen. Die Zuordnung der Schächte (ataN) und die Nummerierung von RAM und M.2 sind angenommen.'],
    ['Sensoren', 'confirmed', 'CPU-Temperatur, Plattentemperaturen und der Lüfterchip IT8613E werden gelesen.'],
  ],
};
const STATUS_PILL = { confirmed: ['ok', 'Bestätigt'], reported: ['accent', 'Gemeldet'], untested: ['warn', 'Ungetestet'] };
const dur = (sec) => { const d = Math.floor(sec / 86400), h = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60); return d ? `${d} d ${h} h` : h ? `${h} h ${m} min` : `${m} min`; };

function updateAbout(s) {
  const p = s.probe || {}, led = p.led || {}, sio = p.superio || {}, mon = s.monitor, hw = s.hardware || {}, inf = s.info || {};
  const rows = MODEL_STATUS[s.model];
  const open = rows ? rows.filter((r) => r[1] === 'untested').map((r) => r[0]) : [];
  $('about-dev').innerHTML = `<p class="about-model"><strong>${esc(s.model || 'unbekanntes Modell')}</strong> <span class="unc-muted">${/^DXP/.test(s.model || '') ? 'DXP-Serie' : ''}</span></p>` +
    (rows ? `<div class="about-status">${rows.map(([n, k, t]) => `<div class="about-srow"><strong>${n}</strong>${U.pill({ tone: STATUS_PILL[k][0], text: STATUS_PILL[k][1] })}<span>${esc(t)}</span></div>`).join('')}</div>`
      : '<p class="unc-note">Für dieses Modell gibt es noch keine Erfahrungswerte: der Dienst liest Werte, schreibt aber nichts. Ein Modellbericht hilft allen Besitzern.</p>') +
    (open.length ? `<p class="unc-note is-warn">Noch nicht bestätigt auf deinem ${esc(s.model)}: ${open.join(', ')}. Zwei Minuten deiner Zeit helfen jedem Besitzer dieses Modells.</p>` : '') +
    `<div class="ctl-row"><a class="unc-btn primary" href="https://github.com/alexanderschubert/ugreen-nas-control-proxmox/issues/new/choose" target="_blank" rel="noopener noreferrer"><span class="unc-ico">${U.icon('check')}</span>Mein Gerät bestätigen</a><a class="led-link" href="https://github.com/alexanderschubert/ugreen-nas-control-proxmox#your-model-your-status" target="_blank" rel="noopener noreferrer">Alle unterstützten Modelle</a></div>`;
  const filled = (hw.memory || []).filter((m) => m.size_mb > 0), ramMb = filled.reduce((n, m) => n + m.size_mb, 0);
  const kv = (l, v) => (v ? `<span>${l}</span><span>${v}</span>` : '');
  const product = { pbs: 'Proxmox Backup Server', pve: 'Proxmox VE', proxmox: 'Proxmox' }[s.platform];
  $('about-sys').innerHTML = kv('Modell', esc(s.model || 'unbekannt')) + kv('BIOS', esc([inf.bios, inf.bios_date].filter(Boolean).join(' · '))) +
    kv('Prozessor', esc([shortCpu(hw.cpu), hw.threads && hw.threads + ' Threads'].filter(Boolean).join(' · '))) + kv('Speicher', ramMb ? ramText(ramMb) + (filled[0] && filled[0].type ? ' ' + esc(filled[0].type) : '') : '') +
    kv('Betriebssystem', esc([product && product + (inf.product_version ? ' ' + inf.product_version : ''), inf.os].filter(Boolean).join(' auf '))) + kv('Kernel', esc(inf.kernel)) + kv('Betriebszeit', inf.uptime_s ? dur(inf.uptime_s) : '') +
    kv('Lüfterchip', mon && mon.base ? 'ITE IT8613E bei ' + esc(mon.base) : 'nicht gelesen') +
    kv('LED-Controller', led.chip_id ? `Kennung ${esc(led.chip_id)}${led.match ? ' (passt)' : ''} bei ${esc(led.addr)}${led.bus ? ' auf ' + esc(led.bus) : ''}` : 'nicht gelesen') +
    kv('Super-I/O', !sio.checked ? 'nicht geprüft (-probe-superio)' : sio.chip_id ? esc(`${sio.chip_id}${sio.chip ? ' (' + sio.chip + ')' : ''} an Port ${sio.port}`) : esc(sio.error || 'nicht gelesen')) +
    kv('I2C', esc(`i2c-dev ${(s.leds && s.leds.i2c_dev_module) ? 'verfügbar' : 'nicht verfügbar'}, Busse: ${(s.leds && s.leds.i2c_buses || []).join(', ') || 'keine'}`)) +
    kv('Schachtzuordnung', 'Schacht n ist der SATA-Anschluss ataN, noch nicht mit „Identifizieren“ bestätigt') +
    kv('Gefundene LEDs', s.led && s.led.looks ? esc(Object.keys(s.led.looks).join(', ')) : 'keine LED-Steuerung für dieses Gerät') +
    kv('Gespeicherte Einstellungen', 'ja, werden beim Start des Dienstes geladen');
  $('about-chips').innerHTML = [s.version && 'v' + s.version, 'MIT-Lizenz', 'DXP2800'].filter(Boolean).map((t) => `<span class="about-chip">${esc(t)}</span>`).join('');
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
  const toCustom = () => { const from = curveOf(cfg); if (from) cfg.points = from.map(([temp, pct]) => ({ temp, pct })); else if (!cfg.points.length) cfg.points = PRESETS.standard.map(([temp, pct]) => ({ temp, pct })); if (cfg.points.length < 2) cfg.points = [{ temp: 40, pct: 40 }, { temp: 70, pct: 100 }]; };
  $('modes').onclick = (e) => { const b = e.target.closest('[data-mode]'); if (!b) return; if (b.dataset.mode === 'custom') toCustom(); cfg.mode = b.dataset.mode; dirty.fan = true; built.fan = ''; buildFanForm(); };
  $('customize').onclick = () => { toCustom(); cfg.mode = 'custom'; dirty.fan = true; built.fan = ''; buildFanForm(); };
  $('chart').addEventListener('pointerdown', (e) => {
    const c = e.target.closest('[data-pt]');
    if (!c || cfg.mode !== 'custom') return;
    e.preventDefault(); dragging = +c.dataset.pt;
    const up = () => { dragging = -1; window.removeEventListener('pointermove', dragPoint); window.removeEventListener('pointerup', up); renderPoints(false); };
    window.addEventListener('pointermove', dragPoint); window.addEventListener('pointerup', up);
  });
  $('points').addEventListener('input', (e) => {
    const t = e.target;
    if (t.dataset.ptt !== undefined) cfg.points[+t.dataset.ptt].temp = +t.value;
    if (t.dataset.ptv !== undefined) cfg.points[+t.dataset.ptv].pct = Math.min(100, Math.max(0, +t.value));
    setDirty(); renderChart(status);
  });
  $('points').addEventListener('click', (e) => {
    const d = e.target.closest('[data-ptdel]');
    if (d) { cfg.points.splice(+d.dataset.ptdel, 1); setDirty(); renderChart(status); renderPoints(true); }
    if (e.target.id === 'pt-add') {
      const p = cfg.points, last = p[p.length - 1], prev = p[p.length - 2];
      const t = Math.min(prev ? Math.round((prev.temp + last.temp) / 2) : last.temp - 10, last.temp - 1);
      p.splice(p.length - 1, 0, { temp: prev && t > prev.temp ? t : last.temp - 5, pct: Math.round(prev ? (prev.pct + last.pct) / 2 : last.pct) });
      setDirty(); renderChart(status); renderPoints(true);
    }
  });
  document.addEventListener('click', (e) => { const g = e.target.closest('[data-nav-go]'); if (g) show(g.dataset.navGo); });
  $('discard-fan').onclick = () => { cfg = JSON.parse(JSON.stringify(status.config)); dirty.fan = false; built.fan = ''; $('save-msg').textContent = 'Ungespeicherte Änderungen'; buildFanForm(); };
  $('save-fan').onclick = async () => {
    const r = await post(cfg);
    if (r.ok) { cfg = r.body; dirty.fan = false; dirty.led = false; built.fan = ''; built.led = ''; $('save-msg').textContent = 'Ungespeicherte Änderungen'; updateSaveBar(); }
    else $('save-msg').textContent = 'Nicht gespeichert: ' + r.body.error;
  };
  $('ctl-on').onchange = async (e) => {
    const want = e.target.checked;
    if (want && !confirm('Der Dienst schreibt dann alle 2 Sekunden in den Lüfterchip und gibt die Werte beim Beenden an den Chip zurück. Einschalten?')) { e.target.checked = false; return; }
    const r = await post(Object.assign({}, status.config, { control: want }));
    if (!r.ok) { e.target.checked = !want; $('ctl-state').textContent = r.body.error; return; }
    cfg.control = want;
  };
  $('bay-list').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-ident]');
    if (!b || b.disabled) return;
    b.disabled = true;
    const r = await fetch('api/led/identify', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ led: b.dataset.ident, on: b.dataset.on === '1' }) });
    if (!r.ok) alert((await r.json()).error || 'Fehler');
    built.drives = ''; poll();
  });
  $('hist-range').onclick = (e) => { const b = e.target.closest('[data-range]'); if (b) { histRange = b.dataset.range; loadHistory(); } };
  $('fb-items').addEventListener('click', (e) => { const b = e.target.closest('[data-fb]'); if (!b) return; fb.ans[b.dataset.fb] = b.dataset.a; buildFeedback(); });
  $('fb-comment').addEventListener('input', updateFeedbackLink);
  $('fb-collect').onclick = () => { fb.summary = fbSummary(status); $('fb-pre').textContent = fb.summary; $('fb-pre').hidden = false; $('fb-copyrow').hidden = false; updateFeedbackLink(); };
  $('fb-copy').onclick = async () => { try { await navigator.clipboard.writeText(fb.summary); $('fb-copied').textContent = 'Kopiert'; } catch (e) { $('fb-copied').textContent = 'Kopieren nicht möglich: markiere den Text von Hand'; } };
  $('upd-body').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-upd]');
    if (!b || b.disabled) return;
    b.disabled = true;
    const sw = b.dataset.upd === 'switch', ch = b.dataset.ch;
    const note = b.dataset.older === '1' ? `\n\nAchtung: Stable ${b.dataset.v} ist älter als die installierte Version ${b.dataset.now}. Neuere Seiten und Funktionen fehlen dort, bis ein neues stabiles Release erscheint.` : '';
    if (sw && !confirm((ch === 'next' ? 'Zum Testkanal wechseln? Der Dienst lädt den neuesten Stand von next herunter, installiert ihn und startet neu. Das ist nicht für den Dauerbetrieb.' : 'Stable installieren? Der Dienst lädt das Paket herunter, installiert es und startet neu.') + note)) { b.disabled = false; return; }
    const r = await fetch('api/update', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(sw ? { action: 'switch', channel: ch } : { action: 'check' }) });
    const j = await r.json();
    if (!r.ok) { alert(j.error || 'Fehler'); b.disabled = false; return; }
    // only a switch is a run that has to end in another version; a check changes nothing
    if (sw) { sessionStorage.removeItem('ugreen-upd-done'); sessionStorage.setItem('ugreen-upd', JSON.stringify({ from: updLast && updLast.version, to: j.target, at: Date.now() })); }
    renderUpdate(j); clearTimeout(updTimer); if (sw || j.busy) updTimer = setTimeout(loadUpdate, 700);
  });
  const touch = () => { dirty.led = true; paintPreview(); };
  const setColor = (keys, v) => { for (const k of keys) ledOf(k).color = v.toLowerCase(); touch(); };
  $('led-mode').onchange = (e) => { cfg.led.mode = e.target.value; dirty.led = true; built.led = ''; buildLedForm(); };
  $('led-body').addEventListener('input', (e) => {
    const t = e.target, row = t.closest('.led-row');
    if (t.dataset.colors) { const keys = t.dataset.colors.split(','); setColor(keys, t.value); row.querySelector('.led-hex').value = t.value.toUpperCase(); row.querySelector('.led-dot').style.setProperty('--c', t.value); }
    if (t.dataset.speed) { speedCfg().colors[t.dataset.speed] = t.value.toLowerCase(); t.closest('.led-speed').querySelector('.led-hex').value = t.value.toUpperCase(); touch(); }
    if (t.dataset.speedhex) { t.classList.toggle('bad', !hexOk(t.value)); if (hexOk(t.value)) { speedCfg().colors[t.dataset.speedhex] = t.value.toLowerCase(); t.closest('.led-speed').querySelector('input[type=color]').value = t.value.toLowerCase(); touch(); } }
    if (t.dataset.hex) { const keys = t.dataset.hex.split(','); t.classList.toggle('bad', !hexOk(t.value)); if (hexOk(t.value)) { setColor(keys, t.value); row.querySelector('input[type=color]').value = t.value.toLowerCase(); row.querySelector('.led-dot').style.setProperty('--c', t.value); } }
  });
  $('led-body').addEventListener('click', (e) => {
    const r = e.target.closest('[data-reset]'), f = e.target.closest('[data-fx]'), g = e.target.closest('[data-mode-go]');
    if (r) { const keys = r.dataset.reset.split(','); for (const k of keys) { ledOf(k).color = LED_DEFAULT[k]; } dirty.led = true; built.led = ''; buildLedForm(); }
    if (f) { for (const k of f.dataset.keys.split(',')) ledOf(k).effect = f.dataset.fx; dirty.led = true; built.led = ''; buildLedForm(); }
    if (g) { cfg.led.mode = g.dataset.modeGo; dirty.led = true; built.led = ''; buildLedForm(); }
  });
  $('speed-on').onchange = (e) => { speedCfg().enabled = e.target.checked; dirty.led = true; built.led = ''; buildLedForm(); };
  $('reset-led').onclick = () => {
    if (!confirm('Alle LEDs auf die Standardfarben, 80 % Helligkeit und „Statisch“ zurücksetzen?')) return;
    for (const [k] of LEDS) cfg.led.manual[k] = { color: LED_DEFAULT[k], effect: 'static' };
    cfg.led.speed = { enabled: false, colors: {} }; cfg.led.brightness = 80; dirty.led = true; built.led = ''; buildLedForm();
  };
  $('night-on').onchange = (e) => { cfg.led.night.enabled = e.target.checked; touch(); };
  $('night-from').onchange = (e) => { cfg.led.night.from = +e.target.value; touch(); };
  $('night-to').onchange = (e) => { cfg.led.night.to = +e.target.value; touch(); };
  $('night-action').onchange = (e) => { cfg.led.night.brightness = e.target.value === 'off' ? 0 : (cfg.led.night.brightness || 10); dirty.led = true; built.led = ''; buildLedForm(); };
  $('led-on').onchange = async (e) => {
    const want = e.target.checked;
    if (want && !confirm('Der Dienst schreibt dann die LED-Farben in den LED-Controller. Beim Ausschalten behalten die LEDs ihren letzten Zustand. Einschalten?')) { e.target.checked = false; return; }
    const r = await post(Object.assign({}, status.config, { led: Object.assign({}, cfg.led, { enabled: want }) }));
    if (!r.ok) { e.target.checked = !want; $('led-state').textContent = r.body.error; return; }
    cfg.led.enabled = want;
  };
  const saveLed = (msg) => async () => { const r = await post(cfg); $(msg).textContent = r.ok ? 'Gespeichert' : r.body.error; if (r.ok) { cfg = r.body; dirty.led = false; built.led = ''; } };
  $('save-led').onclick = saveLed('msg-led');
  $('save-night').onclick = saveLed('msg-night');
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
    if (view === 'history' && Date.now() - histAt > 30000) loadHistory();
    updateOverview(s); updateCase(s); updateSensors(s); updateFans(s); updateLeds(s); updateDrives(s); updateAbout(s);
  } catch (e) { $('online').textContent = 'Offline'; $('online').className = 'unc-pill is-lg is-bad'; }
}

buildNav(); buildViews(); bindEvents();
applyTheme();
show(VIEWS.flatMap(([, i]) => i).some((x) => x[0] === location.hash.slice(1)) ? location.hash.slice(1) : 'overview');
poll(); setInterval(poll, 2000);
