import { imageURL } from './file.js';
const layers={print:'交错印样',proof:'观察校样',aperture:'观察光窗',scratch_proof:'划痕观察校样',remaining:'剩余光窗'};
const pick=(out,layer)=>{
    if(layer==='scratch_proof')return out.scratch?.proof;
    if(layer==='remaining')return out.scratch?.remaining;
    return out[layer];
};
export function show(out,layer) {
    const img=document.querySelector('#preview');
    const caption=document.querySelector('#caption');
    const data=pick(out,layer);
    if(!data){
        img.removeAttribute('src');
        img.alt=layers[layer];
        caption.textContent='本项目没有划痕资料';
        return;
    }
    img.src=imageURL(data);
    img.alt=layers[layer];
    caption.textContent=`${layers[layer]} · ${out.width} × ${out.height} 像素`;
}
