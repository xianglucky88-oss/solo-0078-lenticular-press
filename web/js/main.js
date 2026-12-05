import { boot } from './editor.js';
import { show } from './planes.js';
import { drawMetrics, drawScratch } from './readout.js';
import { bindObserver, updateControls } from './observer.js';
import { bytes,save } from './file.js';
const panel=document.querySelector('#layer');
const scratchOptions=[document.querySelector('#opt-scratch-proof'),document.querySelector('#opt-remaining')];
let report;
const render=(out,input)=>{
    report=out;
    scratchOptions.forEach(option=>{option.disabled=!out.scratch;});
    if(!out.scratch&&(panel.value==='scratch_proof'||panel.value==='remaining'))panel.value='proof';
    show(out,panel.value);
    drawMetrics(out);
    drawScratch(out);
    updateControls(input, out);
};
const work = boot('/api/lenticular-press', render);
bindObserver(work.update);
panel.addEventListener('change',()=>{if(report)show(report,panel.value);});
document.querySelector('#print').addEventListener('click',()=>{if(report)save('柱镜印样.png',bytes(report.print),'image/png');});
document.querySelector('#proof').addEventListener('click',()=>{if(report)save('观察校样.png',bytes(report.proof),'image/png');});
document.querySelector('#sproof').addEventListener('click',()=>{if(report?.scratch)save('划痕观察校样.png',bytes(report.scratch.proof),'image/png');});
document.querySelector('#report').addEventListener('click',()=>{
    if (!report)return;
    const {print,proof,aperture,scratch,...record}=report;
    save('柱镜校样报告.json',JSON.stringify(scratch?{...record,scratch:{metrics:scratch.metrics}}:record,null,2));
});
