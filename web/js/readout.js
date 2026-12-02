import { number } from './dom.js';
import { table } from './table.js';
const percent=value=>value==null?'缺少可见光窗':`${number(value*100,2)}%`;
export function drawMetrics(out) {
    document.querySelector('#pitch').textContent=`${number(out.pitch,4)} 像素`;
    document.querySelector('#light').textContent=percent(out.metrics.mean_aperture);
    document.querySelector('#loss').textContent=percent(out.metrics.crosstalk);
    document.querySelector('#shares').replaceChildren(table(['视图','印样面积','观察来源占比'],out.metrics.shares.map(row=>[row.name,percent(row.print),percent(row.observed)])));
}
