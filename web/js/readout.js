import { number } from './dom.js';
import { table } from './table.js';
const percent=value=>value==null?'缺少可见光窗':`${number(value*100,2)}%`;
const range=pair=>{
    if(pair==null)return'缺少可见光窗';
    const [lo,hi]=pair;
    return Math.abs(hi-lo)<1e-12?percent(lo):`${percent(lo)} – ${percent(hi)}`;
};
export function drawMetrics(out) {
    document.querySelector('#pitch').textContent=`${number(out.pitch,4)} 像素`;
    document.querySelector('#light').textContent=percent(out.metrics.mean_aperture);
    document.querySelector('#loss').textContent=percent(out.metrics.crosstalk);
    document.querySelector('#shares').replaceChildren(table(['视图','印样面积','观察来源占比'],out.metrics.shares.map(row=>[row.name,percent(row.print),percent(row.observed)])));
}
export function drawScratch(out) {
    const box=document.querySelector('#scratch-box');
    if(!out.scratch){box.hidden=true;return;}
    box.hidden=false;
    const m=out.scratch.metrics;
    document.querySelector('#sloss').textContent=range(m.loss);
    document.querySelector('#slight').textContent=range(m.mean_light);
    document.querySelector('#sxtalk').textContent=m.voids?'无光（剩余光为零）':range(m.crosstalk);
    document.querySelector('#sunm').textContent=m.measured?'全部实测':`实测不足，${percent(m.affected)}光量受未测区影响，按透光范围给区间`;
    document.querySelector('#scratch-shares').replaceChildren(table(['视图','剩余光来源占比'],m.shares.map(row=>[row.name,m.voids?'无光':range(row.observed)])));
}
