/**
 * The helper's Mac icon, drawn from the tiles Koati draws
 * (koati's resources/js/lib/koati-tiles.ts).
 *
 * From 128 px up it's the full app icon: the woven K on the linen desk, as
 * koatiapp.com's icon-512 is. Below that, where the weave turns to noise,
 * it's the plain K on paper, the one drawn for small sizes (Derek, 2026-12-05).
 *
 *   node icon/render.mjs ~/Projects/koati   (from helper/, with Playwright installed)
 *   iconutil -c icns icon/AppIcon.iconset -o icon/AppIcon.icns
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const koati = resolve(process.argv[2] ?? '../../koati');
const playwright = await import(pathToFileURL(resolve(koati, 'node_modules/@playwright/test/index.js')).href);
const { chromium } = playwright.default ?? playwright;
const { LINEN, LINEN_STITCH, THREAD, TILES } = await import(pathToFileURL(resolve(koati, 'resources/js/lib/koati-tiles.ts')).href);
const out = resolve(import.meta.dirname);
const set = resolve(out, 'AppIcon.iconset');
mkdirSync(set, { recursive: true });

const grads = TILES.map((t, i) => `<linearGradient id="g${i}" x1="${t.angle[0]}" y1="${t.angle[1]}" x2="${t.angle[2]}" y2="${t.angle[3]}"><stop offset="0" stop-color="${t.from}"/><stop offset="1" stop-color="${t.to}"/></linearGradient>`).join('');
const weaves = TILES.map((t, i) => `<pattern id="w${i}" patternUnits="userSpaceOnUse" x="${t.weave.x}" y="${t.weave.y}" width="${t.weave.w * t.weave.cell}" height="${t.weave.h * t.weave.cell}"><path d="${t.weave.d}" transform="scale(${t.weave.cell})" fill="${THREAD.ink}" fill-opacity="${THREAD.opacity}" shape-rendering="crispEdges"/></pattern>`).join('');

// The Mac's grid: a 1024 canvas, an 824 rounded square at 100. The tiles'
// 600 box keeps to its middle 60%, as Koati's icon-512 does.
function icon(woven) {
    const tiles = TILES.map((t, i) => `<path d="${t.d}" fill="url(#g${i})"/>${woven ? `<path d="${t.d}" fill="url(#w${i})"/>` : ''}`).join('');
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><defs>${grads}${woven ? weaves : ''}
<clipPath id="sq"><rect x="100" y="100" width="824" height="824" rx="185"/></clipPath>
<pattern id="linen" patternUnits="userSpaceOnUse" width="${40 * 0.824}" height="${40 * 0.824}"><path d="${LINEN_STITCH}" transform="scale(${8 * 0.824})" fill="${LINEN.light.stitch}" shape-rendering="crispEdges"/></pattern>
<filter id="out" x="-20%" y="-20%" width="140%" height="140%"><feDropShadow dx="0" dy="10" stdDeviation="12" flood-color="#000" flood-opacity="0.22"/></filter>
<filter id="s" x="-40%" y="-40%" width="180%" height="190%"><feDropShadow dx="0" dy="28" stdDeviation="34" flood-color="#161513" flood-opacity="0.16"/></filter></defs>
<rect x="100" y="100" width="824" height="824" rx="185" fill="${LINEN.light.paper}" filter="url(#out)"/>
<g clip-path="url(#sq)">${woven ? '<rect x="100" y="100" width="824" height="824" fill="url(#linen)"/>' : ''}
<g transform="translate(264.8 264.8) scale(${494.4 / 600})"><g filter="url(#s)">${tiles}</g></g></g>
<rect x="100.5" y="100.5" width="823" height="823" rx="184.5" fill="none" stroke="#000" stroke-opacity="0.06"/></svg>`;
}

writeFileSync(resolve(out, 'AppIcon.svg'), icon(true));
const browser = await chromium.launch();
const page = await browser.newPage();
for (const [name, px] of [['16x16', 16], ['16x16@2x', 32], ['32x32', 32], ['32x32@2x', 64], ['128x128', 128], ['128x128@2x', 256], ['256x256', 256], ['256x256@2x', 512], ['512x512', 512], ['512x512@2x', 1024]]) {
    await page.setViewportSize({ width: px, height: px });
    await page.setContent(`<style>*{margin:0;background:transparent}svg{display:block;width:${px}px;height:${px}px}</style>${icon(px >= 128)}`);
    await page.screenshot({ path: resolve(set, `icon_${name}.png`), omitBackground: true, clip: { x: 0, y: 0, width: px, height: px } });
}
await browser.close();
