import { client } from './http.js';
import { save, bytes, imageURL } from './file.js';
import { table } from './table.js';
import { status } from './status.js';

const api = client('/api/lenticular-press/split');
const editor = document.querySelector('#source');
const reportStatus = status(document.querySelector('#status'));
const layerSelect = document.querySelector('#layer');
const preview = document.querySelector('#preview');
const caption = document.querySelector('#caption');
const sheetSelect = document.querySelector('#placement-sheet');
const offsetInput = document.querySelector('#placement-offset');

let request = null;
let report = null;
let currentLayer = 'proof';

function showError(error) {
    reportStatus(error.message || String(error), true);
}

function readEditor() {
    if (editor.value.length > 32 * 1024 * 1024) throw new Error('工单 JSON 超过体积上限');
    try {
        return JSON.parse(editor.value);
    } catch {
        throw new Error('请检查工单 JSON 格式');
    }
}

async function submit(value) {
    reportStatus('计算分幅与柱镜校样中…');
    const out = await api.run(value);
    request = value;
    report = out;
    editor.value = JSON.stringify(value, null, 2);
    render();
    reportStatus('计算完成：已选择最少印张方案');
}

function renderSummary() {
    const p = report.plan;
    document.querySelector('#full-size').textContent = `${p.full_width} × ${p.full_height} 像素（整幅纸面原点 0,0）`;
    document.querySelector('#pitch').textContent = `${p.pitch.toFixed(6)} 像素/柱（相位 ${p.lens_phase}）`;
    document.querySelector('#selected').textContent = p.selected_candidate_indices.join(' → ') || '无需拼缝';
    document.querySelector('#sheet-count').textContent = `${p.sheet_count} 张；顺序 ${p.stack_order.join(' → ')}`;
    document.querySelector('#paper').textContent = `${p.base_color}（RGB ${p.paper_rgb.join(',')}）`;
}

function renderCandidates() {
    const rows = report.plan.candidates.map(c => [
        c.index,
        c.id || '—',
        c.x,
        c.tolerance,
        c.seam_valid ? '是' : '否',
        c.column ? `${c.column.left.toFixed(3)}–${c.column.right.toFixed(3)}（#${c.column.index}）` : '—',
        c.crossing_by ? c.crossing_by.toFixed(6) : '—',
        `${c.first_sheet_width}${c.first_sheet_fits ? ' ≤' : ' >'}${report.plan.max_sheet_width}`,
        c.reason || '—',
    ]);
    const host = document.querySelector('#candidates');
    host.replaceChildren(table(['序号', '编号', '名义 x', '公差 ±', '同柱内', '允许完整柱范围', '越界像素', '首幅含血宽', '说明'], rows));
}

function renderSheets() {
    const p = report.plan;
    const rows = p.sheets.map((s, i) => {
        const download = document.createElement('button');
        download.type = 'button';
        download.textContent = `下载 ${s.id}.png`;
        download.addEventListener('click', () => save(`sheet-${i + 1}.png`, bytes(s.png), 'image/png'));
        return [
            s.id,
            `[${s.source_x}, ${s.source_right})`,
            s.source_width,
            `[${s.body_x}, ${s.body_x + s.body_width})`,
            `${s.left_cut_local} / ${s.right_cut_local}`,
            s.source_left_phase.toFixed(3),
            download,
        ];
    });
    document.querySelector('#sheets').replaceChildren(
        table(['印片', '送印源范围', '文件宽', '裁后正文范围', '左/右裁切线局部 x', '文件左缘柱相位', '分幅文件'], rows),
    );

    const previousSheet = sheetSelect.value;
    sheetSelect.replaceChildren(...p.sheets.map(s => new Option(s.id, s.id)));
    if (p.sheets.some(s => s.id === previousSheet)) sheetSelect.value = previousSheet;

    const previousLayer = currentLayer;
    layerSelect.replaceChildren(
        new Option('整块柱镜观察校样', 'proof'),
        new Option('实物层复装图', 'assembly'),
        ...p.sheets.map((s, i) => new Option(`分幅印刷文件 ${s.id}`, `sheet:${i}`)),
    );
    currentLayer = [...layerSelect.options].some(o => o.value === previousLayer) ? previousLayer : 'proof';
    layerSelect.value = currentLayer;
    showLayer();
}

function renderDiagnostics() {
    const a = report.assembly;
    const host = document.querySelector('#diagnostics');
    host.replaceChildren();
    const phaseRows = (a.sheet_phases || []).map(p => [
        p.sheet_id,
        p.nominal_placement_x,
        p.placed_x,
        p.offset_x,
        Number(p.phase_shift_periods).toFixed(4),
        Number(p.lens_phase_at_placed_left).toFixed(4),
    ]);
    if (phaseRows.length) {
        host.append(table(
            ['印片', '名义 x', '实贴 x', '整数偏移', '相位偏移（柱周期）', '实贴左缘柱相位'],
            phaseRows,
        ));
    }
    const gapRows = a.gaps.map(g => [g.x, g.width, g.color]);
    const overlapRows = a.overlaps.map(o => [o.x, o.width, o.lower_sheet_id, o.top_sheet_id, o.top_z]);
    if (gapRows.length) host.append(table(['露底起点 x', '宽度', '纸底颜色'], gapRows));
    if (overlapRows.length) host.append(table(['重叠起点 x', '宽度', '下层', '表层', 'Z 顺序'], overlapRows));
    if (!gapRows.length && !overlapRows.length) {
        const p = document.createElement('p');
        p.textContent = '当前偏移记录无空隙或重叠（零偏移时按整幅原稿坐标精确复装；相位表仍记录各片与整块柱镜的相位关系）。';
        host.append(p);
    }
}

function showLayer() {
    if (!report) return;
    const p = report.plan;
    const a = report.assembly;
    let base64;
    let name;
    let label;
    if (currentLayer === 'proof') {
        base64 = a.proof_png;
        name = 'split-observation-proof.png';
        label = `整块柱镜观察校样 · ${p.full_width}×${p.full_height}`;
    } else if (currentLayer === 'assembly') {
        base64 = a.assembly_png;
        name = 'split-assembly.png';
        label = `实贴实物层复装 · 空隙填 ${p.base_color}，重叠按工单 Z 顺序`;
    } else {
        const index = Number(currentLayer.split(':')[1]);
        const sheet = p.sheets[index];
        base64 = sheet.png;
        name = `sheet-${index + 1}.png`;
        label = `${sheet.id} 送印文件 · 源范围 [${sheet.source_x}, ${sheet.source_right}) · ${sheet.source_width}px`;
    }
    preview.src = imageURL(base64);
    preview.alt = label;
    caption.textContent = label;
    document.querySelector('#download-preview').onclick = () => save(name, bytes(base64), 'image/png');
}

function render() {
    renderSummary();
    renderCandidates();
    renderSheets();
    renderDiagnostics();
}

async function loadSample() {
    const value = await api.sample();
    request = value;
    editor.value = JSON.stringify(value, null, 2);
    await submit(value);
}

document.querySelector('#sample').addEventListener('click', () => loadSample().catch(showError));
document.querySelector('#compute').addEventListener('click', () => {
    try {
        submit(readEditor()).catch(showError);
    } catch (error) {
        showError(error);
    }
});
document.querySelector('#upload').addEventListener('change', event => {
    const file = event.target.files[0];
    event.target.value = '';
    if (!file) return;
    if (file.size > 32 * 1024 * 1024) return showError(new Error('文件超过体积上限'));
    file.text().then(text => {
        const value = JSON.parse(text);
        editor.value = JSON.stringify(value, null, 2);
        return submit(value);
    }).catch(showError);
});
layerSelect.addEventListener('change', () => {
    currentLayer = layerSelect.value;
    showLayer();
});
document.querySelector('#add-placement').addEventListener('click', () => {
    try {
        const value = readEditor();
        const sheetID = sheetSelect.value;
        const offset = Number(offsetInput.value);
        if (!Number.isInteger(offset)) throw new Error('水平偏移必须是整数像素');
        value.placements = (value.placements || []).filter(p => p.sheet_id !== sheetID);
        value.placements.push({ sheet_id: sheetID, offset_x: offset });
        submit(value).catch(showError);
    } catch (error) {
        showError(error);
    }
});
document.querySelector('#clear-placements').addEventListener('click', () => {
    try {
        const value = readEditor();
        value.placements = [];
        submit(value).catch(showError);
    } catch (error) {
        showError(error);
    }
});
async function demoRecord(offset) {
    const value = await api.sample();
    value.placements = [{ sheet_id: 'sheet-3', offset_x: offset }];
    sheetSelect.value = 'sheet-3';
    offsetInput.value = String(offset);
    await submit(value);
}
document.querySelector('#demo-gap').addEventListener('click', () => demoRecord(2).catch(showError));
document.querySelector('#demo-overlap').addEventListener('click', () => demoRecord(-2).catch(showError));
document.querySelector('#download-workorder').addEventListener('click', () => {
    if (!report) return;
    const dto = {
        ...report.plan,
        sheets: report.plan.sheets.map((s, i) => ({ ...s, png: undefined, file: `sheet-${i + 1}.png` })),
    };
    save('大幅分幅工单.json', JSON.stringify(dto, null, 2), 'application/json');
});
document.querySelector('#download-report').addEventListener('click', () => {
    if (report) save('split-report.json', JSON.stringify(report, null, 2), 'application/json');
});

loadSample().catch(showError);
