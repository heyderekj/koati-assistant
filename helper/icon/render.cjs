const fs=require('fs');const {chromium}=require('playwright');
const svg=fs.readFileSync('/home/user/koati/public/favicon.svg','utf8');
const inner=svg.replace(/^[\s\S]*?<svg[^>]*>/,'').replace(/<\/svg>\s*$/,'').replace(/<!--[\s\S]*?-->/,'');
// macOS icon grid: 1024 canvas, 824 squircle at 100, K in the middle ~56% of the squircle
const icon=`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">
<defs><filter id="sh" x="-20%" y="-20%" width="140%" height="140%"><feDropShadow dx="0" dy="10" stdDeviation="12" flood-color="#000" flood-opacity="0.22"/></filter>
<linearGradient id="paper" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="hsl(40 18% 98%)"/><stop offset="1" stop-color="hsl(40 14% 93%)"/></linearGradient></defs>
<rect x="100" y="100" width="824" height="824" rx="185" fill="url(#paper)" filter="url(#sh)"/>
<rect x="100.5" y="100.5" width="823" height="823" rx="184.5" fill="none" stroke="#000" stroke-opacity="0.06"/>
<svg x="262" y="262" width="500" height="500" viewBox="-8 -8 616 616">${inner}</svg></svg>`;
fs.writeFileSync(process.argv[2]+'/AppIcon.svg',icon);
(async()=>{const b=await chromium.launch();const p=await b.newPage();
for(const s of [16,32,64,128,256,512,1024]){await p.setViewportSize({width:s,height:s});
await p.setContent(`<style>*{margin:0;background:transparent}svg{display:block;width:${s}px;height:${s}px}</style>${icon}`);
await p.screenshot({path:`${process.argv[2]}/icon_${s}.png`,omitBackground:true,clip:{x:0,y:0,width:s,height:s}});}
await b.close();})();
