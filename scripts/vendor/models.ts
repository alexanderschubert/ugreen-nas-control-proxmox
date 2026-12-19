// Writes the model catalogue of the demo mode from the model registry of the Unraid plugin: per model its name, series, DMI name, the status
// of each capability there, and the sample hardware (bays, network ports, SSDs, memory) that the case drawings show.
// Run by scripts/vendor-models.sh. Usage: bun models.ts <path to the plugin checkout> <output file>
import { writeFileSync } from 'fs';
const orig = process.argv[2], out = process.argv[3];
if (!orig || !out) throw new Error('usage: bun models.ts <plugin checkout> <output file>');
const { loadModels } = await import(`${orig}/web/models/index`);
const { hardware } = await import(`${orig}/web/models/fixture`);
const models = await loadModels();
const catalogue = models.map((m: any) => {
    const hw = hardware(m);
    const { ok, ...rest } = hw;
    // The roles are Unraid's (disk1, parity, cache); Proxmox has none.
    for (const b of rest.bays) delete b.role;
    for (const n of rest.nvme) delete n.role;
    const status: Record<string, string> = {};
    for (const [k, v] of Object.entries(m.verified || {})) status[k] = (v as any).status;
    return {
        id: m.id,
        name: m.name,
        series: m.series,
        dmi: m.fixtureDmi,
        cpu: m.cpu,
        led: m.led,
        status,
        hardware: rest,
    };
});
writeFileSync(out, JSON.stringify(catalogue, null, 1) + '\n');
console.log('models:', catalogue.length);
