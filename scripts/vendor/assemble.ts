// Takes pieces of the Unraid plugin's page code that are closures inside app.ts (the case drawings) and puts them into a module of
// their own, plus an entry that exposes the pure markup functions as window.UncUI. Run by scripts/vendor-plugin-ui.sh.
import { readFileSync, writeFileSync } from 'fs';
// Usage: bun assemble.ts <work dir with a copy of web/src of the Unraid plugin>
const src = process.argv[2];
if (!src) throw new Error('usage: bun assemble.ts <copy of web/src>');
const app = readFileSync(`${src}/features/nas/app.ts`, 'utf8').split('\n');
const range = (a: number, b: number) => app.slice(a - 1, b).join('\n');
const find = (re: RegExp) => app.findIndex(l => re.test(l)) + 1;
const block = (startRe: RegExp) => { // from a declaration line to the line before the next blank-line-then-declaration at the same indent
    const s = find(startRe); let e = s;
    while (e < app.length && !/^    \}\s*;?$|^    \S.*;$|^        `;?$/.test(app[e - 1]) ) e++;
    return range(s, e);
};
const rj45 = range(find(/^    const rj45 =/), find(/^    const rj45 =/) + 8);
const parts = [
    rj45,
    range(find(/^    const fanStalled =/), find(/^    const lanHtml =/) + 6),
    range(find(/^    const DRIVE_HDD_SVG =/), find(/^    const DRIVE_HDD_SVG =/) + 3),
    range(find(/^    const REAR_FAN_SVG =/), find(/^    const REAR_FAN_SVG =/) + 1),
    range(find(/^    function rear6800Html/), find(/^    function renderRear/) - 1),
    range(find(/^    function ssdUseText/), find(/^    function setHint/) - 1),
];
// renderRear and renderInside write into the DOM; the page here wants the markup, so the dispatch is rewritten to return it.
const renderRear = range(find(/^    function renderRear/), find(/^    const UNRAID_MARK/) - 1)
    .replace('function renderRear(hw: Hardware, target = \'#unc-rear\'): void {', 'function rearHtml(hw: Hardware): string {')
    .replace(/q\(target\)\.innerHTML = /g, 'return ');
if (/\bq\(/.test(renderRear)) throw new Error('renderRear still touches the DOM');
const insideHtml = `
function insideInfo(hw: Hardware): { html: string; board: boolean; hint: Key | undefined } | null {
    const model: any = caseModel(hw);
    if (model.noInside) return null;
    const board = (html: string, hint: Key | undefined = model.hint) => ({ html, board: true, hint });
    if (model.inside4800) return board(inside4800Html(hw));
    if (model.inside4800gt) return board(inside4800gtHtml(hw));
    if (model.inside2800gt) return board(inside2800gtHtml(hw, model.insideTitles));
    if (model.inside480) return board(inside480Html(hw), model.hint2 ?? model.hint);
    if (model.inside8800) return board(inside8800Html(hw));
    if (model.inside6011) return board(inside6011Html(hw));
    if (model.inside6800) return board(inside6800Html(hw));
    return { html: insideListHtml(hw), board: false, hint: model.hint };
}
`;
parts.push(renderRear, insideHtml);
const prelude = `import { SOCKET, caseModel, socket, type SocketKind } from './components/front';
import { escapeHtml } from '../../core/html';
import { t } from './text';
import { degCompact, fmtRam, fmtSize, friendly, speedText, tempClass } from '../../core/format';
import { fanIcon } from '../../core/fanspin';
import { fanName, ssdRoleText } from './names';
import { caseNetworkPorts } from './case-network';
import type { Bay, Dimm, Fan, Hardware, NetPort, Nvme } from '../../core/contract';
type Key = any;
export const ctx: { data: any; netAct: Map<string, string> } = { data: null, netAct: new Map() };
const state = ctx;
const netAct = ctx.netAct;
const loaded = (): any => ctx.data || { fans: [] };
`;
let body = parts.join('\n\n');
// BRAND_SVG lives right before rear2800Html in the range above (rearKit .. rear4600 start)
writeFileSync(`${src}/features/nas/case-parts.ts`, prelude + body + '\nexport { rear2800Html, inside2800gtHtml, rearHtml, insideInfo, DRIVE_HDD_SVG, DRIVE_SSD_SVG };\n');
writeFileSync(`${src}/entry.ts`, `import { de } from './features/nas/i18n/de';
import { en } from './features/nas/i18n/en';
(window as any).UNC_I18N = { de, en };
(window as any).UGREEN_NAS_LANG = (window as any).UGREEN_NAS_LANG || 'de';
import * as front from './features/nas/components/front';
import * as ui from './features/nas/ui/components';
import * as parts from './features/nas/case-parts';
import { NAS_ICONS } from './core/icons';
import { fanIcon } from './core/fanspin';
import { t } from './features/nas/text';
(window as any).UncUI = { ...front, ...ui, ...parts, NAS_ICONS, fanIcon, t };
`);
console.log('assembled', body.split('\n').length, 'lines');
