import { client } from './http.js';
import { status } from './status.js';
import { table } from './table.js';
import { element, number } from './dom.js';
import { bytes, save, imageURL } from './file.js';

const api = client('/api/lenticular-press');
const editor = document.querySelector('#calib-source');
const runButton = document.querySelector('#calib-run');
const sampleButton = document.querySelector('#calib-sample');
const leaveButton = document.querySelector('#calib-leaveout');
const upload = document.querySelector('#calib-upload');
const downloadButton = document.querySelector('#calib-download');
const reportNode = status(document.querySelector('#calib-status'));
const verdict = document.querySelector('#calib-verdict');
const segmentBox = document.querySelector('#calib-segments');
const measurementBox = document.querySelector('#calib-measurements');
const proofBox = document.querySelector('#calib-proofs');
const maxJSON = 32 * 1024 * 1024;

let lastReport = null;
let active = false;

const VERDICT = {
    deliverable: ['可交付 · 确定颜色观察校样', '全部仍可行响应均使总光大于零，且颜色范围落在指定误差内。'],
    no_light: ['无光反馈', '存在仍可行响应使总光为零，无法形成观察校样；请检查亮带覆盖与响应下界。'],
    ambiguous: ['响应不唯一且影响校样', '保留响应的颜色传播范围超出指定误差，不能交付确定颜色校样；请补充区分性/单侧试条。'],
    conflict: ['证据冲突', '拟合与留出实测无法同时满足，不存在保留响应；请核对相位区间、测窗位置与误差范围。'],
};

function fmt(v, digits = 3) {
    return Number.isFinite(v) ? number(v, digits) : '—';
}
function range(lo, hi, digits = 3) {
    return `[${fmt(lo, digits)}, ${fmt(hi, digits)}]`;
}
function triplet(v, digits = 3) {
    return `(${fmt(v[0], digits)}, ${fmt(v[1], digits)}, ${fmt(v[2], digits)})`;
}
function coeffList(values) {
    return values.map(v => fmt(v, 3)).join(' · ');
}

function setBusy(busy) {
    active = busy;
    runButton.disabled = busy;
    sampleButton.disabled = busy;
    leaveButton.disabled = busy;
    downloadButton.disabled = busy || !lastReport;
}

function parseEditor() {
    if (editor.value.length > maxJSON) throw new Error('校准工单超过体积上限');
    try {
        return JSON.parse(editor.value);
    } catch {
        throw new Error('请检查校准工单 JSON 格式');
    }
}

async function analyze(request) {
    setBusy(true);
    reportNode('校准求解中…');
    try {
        const out = await api.calibrate(request);
        lastReport = out;
        render(out);
        reportNode(`校准完成：${out.message}`);
        downloadButton.disabled = false;
    } catch (error) {
        lastReport = null;
        render(null);
        reportNode(error.message, true);
        verdict.className = 'verdict verdict-conflict';
        verdict.textContent = `分析失败：${error.message}`;
    } finally {
        setBusy(false);
    }
}

async function runEditor() {
    if (active) return;
    try {
        await analyze(parseEditor());
    } catch (error) {
        reportNode(error.message, true);
    }
}

async function loadSampleAndRun(mutate) {
    if (active) return;
    setBusy(true);
    reportNode('载入内置校准工单样例…');
    try {
        const request = await api.calibrationSample();
        if (mutate) mutate(request);
        editor.value = JSON.stringify(request, null, 2);
        setBusy(false);
        await analyze(request);
    } catch (error) {
        setBusy(false);
        reportNode(error.message, true);
    }
}

function render(report) {
    if (!report) {
        segmentBox.replaceChildren();
        measurementBox.replaceChildren();
        proofBox.replaceChildren();
        return;
    }
    const [title, detail] = VERDICT[report.status] || [report.status, report.message];
    verdict.className = `verdict verdict-${report.status}`;
    verdict.replaceChildren(
        element('strong', title),
        element('span', report.message || detail),
    );

    const conflict = report.status === 'conflict';
    segmentBox.replaceChildren(table(
        ['分段', '拟合可行范围 τ', '留出核对后保留范围 τ'],
        report.segments.map(s => [
            `${s.id} ${s.label}`,
            range(s.fit_min, s.fit_max),
            conflict ? '— 无保留响应' : range(s.min, s.max),
        ]),
    ));

    measurementBox.replaceChildren(table(
        ['试条 / 实测', '角色', '几何面积系数（分段顺序）', '实测亮度区间', '拟合预测', '保留预测', '核对'],
        report.measurements.map(m => {
            const check = m.role === 'heldout'
                ? (m.compatible ? '留出核对通过' : '超出拟合可行域')
                : '拟合输入';
            return [
                `${m.strip_id} / ${m.measurement_id}`,
                m.role === 'heldout' ? '留出' : '拟合',
                coeffList(m.coefficients),
                range(m.observed_min, m.observed_max, 4),
                range(m.fit_pred_min, m.fit_pred_max, 4),
                conflict ? '—' : range(m.retained_pred_min, m.retained_pred_max, 4),
                check,
            ];
        }),
    ));

    proofBox.replaceChildren(...report.proofs.map(renderProofCard));
}

function imageFigure(label, base64, filename) {
    const fig = element('figure', '', 'calib-figure');
    const img = document.createElement('img');
    img.src = imageURL(base64);
    img.alt = label;
    img.loading = 'lazy';
    fig.append(img);
    const cap = element('figcaption', label);
    const dl = element('button', '下载 PNG', 'calib-img-download');
    dl.type = 'button';
    dl.addEventListener('click', () => save(filename, bytes(base64), 'image/png'));
    fig.append(cap, dl);
    return fig;
}

function renderProofCard(p) {
    const card = element('article', '', `proof-card proof-${p.status}`);
    const head = element('div', '', 'proof-card-head');
    head.append(element('h4', `${p.label}（${p.id}）`));
    const badge = element('span', proofBadge(p.status), `badge badge-${p.status}`);
    head.append(badge);
    card.append(head);

    const dl = document.createElement('dl');
    const rows = [
        ['颜色极差 / 允许误差', `${fmt(p.color_spread, 4)} / ${fmt(p.color_tolerance, 3)}`],
        ['总线性光范围（归一前净亮度合计）', range(p.total_light_min, p.total_light_max, 2)],
        ['平均透过率范围', range(p.transmittance_min, p.transmittance_max)],
        ['整图归一颜色范围 R/G/B', `${triplet(p.color_min, 4)} → ${triplet(p.color_max, 4)}`],
        ['确认 / 不可确认 / 无光像素', `${p.confirmable_pixels} / ${p.unconfirmable_pixels} / ${p.dark_pixels}`],
    ];
    for (const [k, v] of rows) {
        const dt = document.createElement('dt');
        dt.textContent = k;
        const dd = document.createElement('dd');
        dd.textContent = v;
        dl.append(dt, dd);
    }
    card.append(dl);

    card.append(table(
        ['原稿视图', '各通道线性光合计范围 R/G/B（归一前）', '净亮度合计范围'],
        p.views.map(v => [
            v.name,
            `${triplet(v.linear_min, 2)} → ${triplet(v.linear_max, 2)}`,
            range(v.brightness_min, v.brightness_max, 2),
        ]),
    ));

    const gallery = element('div', '', 'calib-gallery');
    gallery.append(
        imageFigure('观察校样（代表可行响应，含亮度）', p.proof_png, `校准观察校样-${p.id}.png`),
        imageFigure('归一前净亮度图', p.net_png, `校准净亮度-${p.id}.png`),
        imageFigure('区域确认图（彩色=颜色确定；品红纹=不可确认；灰=无光）', p.confirm_map_png, `区域确认图-${p.id}.png`),
    );
    card.append(gallery);
    return card;
}

function proofBadge(status) {
    return { deliverable: '可交付', no_light: '无光', ambiguous: '颜色不唯一', conflict: '证据冲突' }[status] || status;
}

runButton.addEventListener('click', runEditor);
sampleButton.addEventListener('click', () => loadSampleAndRun(null));
leaveButton.addEventListener('click', () => loadSampleAndRun(req => {
    req.exclude = ['fit-left'];
}));
upload.addEventListener('change', () => {
    const file = upload.files[0];
    upload.value = '';
    if (!file) return;
    if (file.size > maxJSON) return reportNode('文件超过体积上限', true);
    file.text().then(text => {
        editor.value = text;
        return runEditor();
    }).catch(() => reportNode('所选文件无法读取', true));
});
downloadButton.addEventListener('click', () => {
    if (!lastReport) return;
    const { proof_png, net_png, confirm_map_png, ...record } = lastReport;
    save('实测响应校准报告.json', JSON.stringify(record, null, 2));
});

// 工作台打开即载入内置校准工单并完成首次分析。
loadSampleAndRun(null);
