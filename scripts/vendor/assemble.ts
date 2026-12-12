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
    range(find(/^    const BRAND_DOTS_SVG =/), find(/^    const BRAND_DOTS_SVG =/) + 1),
    range(find(/^    const rearKit =/), find(/^    function rear4600Html/) - 3),
    range(find(/^    function ssdUseText/), find(/^    function inside6800Html/) - 1),
    range(find(/^    const wideRam =/), find(/^    function inside480Html/) - 1),
];
const prelude = `import { SOCKET, caseModel, type SocketKind } from './components/front';
import { escapeHtml } from '../../core/html';
import { t } from './text';
import { degCompact, fmtRam, fmtSize, speedText, tempClass } from '../../core/format';
import { fanIcon } from '../../core/fanspin';
import { fanName, ssdRoleText } from './names';
import type { Bay, Dimm, Fan, Hardware, NetPort, Nvme } from '../../core/contract';
type Key = any;
export const ctx: { data: any; netAct: Map<string, string> } = { data: null, netAct: new Map() };
const state = ctx;
const netAct = ctx.netAct;
const loaded = (): any => ctx.data || { fans: [] };
`;
let body = parts.join('\n\n');
// BRAND_SVG lives right before rear2800Html in the range above (rearKit .. rear4600 start)
writeFileSync(`${src}/features/nas/case-parts.ts`, prelude + body + '\nexport { rear2800Html, inside2800gtHtml, DRIVE_HDD_SVG, DRIVE_SSD_SVG };\n');
writeFileSync(`${src}/entry.ts`, `import { de } from './features/nas/i18n/de';
import { en } from './features/nas/i18n/en';
(window as any).UNC_I18N = { de, en };
(window as any).UGREEN_NAS_LANG = (window as any).UGREEN_NAS_LANG || 'de';
import * as front from './features/nas/components/front';
import * as ui from './features/nas/ui/components';
import * as parts from './features/nas/case-parts';
import { NAS_ICONS } from './core/icons';
import { fanIcon } from './core/fanspin';
(window as any).UncUI = { ...front, ...ui, ...parts, NAS_ICONS, fanIcon };
`);
console.log('assembled', body.split('\n').length, 'lines');
