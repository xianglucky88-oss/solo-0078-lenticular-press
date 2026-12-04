import { boot } from './editor.js';
import { show } from './planes.js';
import { drawMetrics } from './readout.js';
import { bindObserver, updateControls } from './observer.js';
import { bytes,save } from './file.js';
import './calibration.js';
const panel=document.querySelector('#layer');
let report;
const render=(out,input)=>{
    report=out;
    show(out,panel.value);
    drawMetrics(out);
    updateControls(input, out);
};
const work = boot('/api/lenticular-press', render);
bindObserver(work.update);
panel.addEventListener('change',()=>{if(report)show(report,panel.value);});
document.querySelector('#print').addEventListener('click',()=>{if(report)save('柱镜印样.png',bytes(report.print),'image/png');});
document.querySelector('#proof').addEventListener('click',()=>{if(report)save('观察校样.png',bytes(report.proof),'image/png');});
document.querySelector('#report').addEventListener('click',()=>{
    if (!report)return;
    const {print,proof,aperture,...record}=report;
    save('柱镜校样报告.json',JSON.stringify(record,null,2));
});
