import { imageURL } from './file.js';
const layers={print:'交错印样',proof:'观察校样',aperture:'观察光窗'};
export function show(out,layer) {
    const img=document.querySelector('#preview');
    img.src=imageURL(out[layer]);
    img.alt=layers[layer];
    document.querySelector('#caption').textContent=`${layers[layer]} · ${out.width} × ${out.height} 像素`;
}
