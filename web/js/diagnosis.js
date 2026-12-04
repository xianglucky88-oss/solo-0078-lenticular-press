import { client } from './http.js';
import { status } from './status.js';
import { element, number } from './dom.js';
import { table } from './table.js';
import { save } from './file.js';

const path = '/api/lenticular-press/trial-diagnosis';
const api = client(path);
const source = document.querySelector('#diag-source');
const readout = document.querySelector('#diag-readout');
const categories = document.querySelector('#diag-categories');
const reportButton = document.querySelector('#diag-report');
const report = status(document.querySelector('#diag-status'));
let latest = null;

const verdictLevel = verdict => {
    if (verdict === 'evidence_conflict') return 'error';
    if (verdict === 'inconclusive') return 'warn';
    return 'info';
};

const row = (term, value) => {
    const dt = element('dt', term);
    const dd = element('dd', value);
    return [dt, dd];
};

function drawReadout(out) {
    readout.replaceChildren();
    const s = out.scale_feasible;
    const p = out.pitch_feasible;
    const items = [
        ['结论', out.verdict_label],
        ['名义打印周期 (mm)', number(out.nominal_print_pitch_mm, 5)],
        ['名义实体柱距 (mm)', number(out.nominal_lens_pitch_mm, 5)],
        ['比例可行范围', s ? `${number(s.min, 6)} – ${number(s.max, 6)}` : '无可行比例'],
        ['柱距可行范围 (mm)', p ? `${number(p.min, 6)} – ${number(p.max, 6)}` : '无可行柱距'],
        ['沿用原印张/校样', out.reused_original_sheet_and_proof ? '是' : '否'],
    ];
    for (const [term, value] of items) {
        const [dt, dd] = row(term, value);
        if (term === '结论') {
            const verdict = element('span', value, 'verdict');
            verdict.dataset.level = verdictLevel(out.verdict);
            dd.replaceChildren(verdict);
        }
        readout.append(dt, dd);
    }
}

function drawCategories(out) {
    categories.replaceChildren();
    if (!out.categories.length) {
        categories.append(element('p', '没有能解释全部实测的纠偏类别。'));
        return;
    }
    for (const cat of out.categories) {
        const block = element('div');
        block.append(element('h3', `${cat.name}（${cat.code}）`));
        const head = ['测点', '位置', '实测(圈)', '预测(圈)', '补整圈', '残差(圈)', '容差内'];
        const rows = cat.params.phases.map(ph => [
            ph.label,
            `${number(ph.sheet_mm, 2)} mm`,
            number(ph.measured_turns, 4),
            number(ph.predicted_turns, 4),
            ph.whole_turns,
            number(ph.residual_turns, 5),
            ph.within_tolerance ? '是' : '否',
        ]);
        block.append(table(head, rows));
        categories.append(block);
    }
}

async function runDiagnosis() {
    let input;
    try {
        input = JSON.parse(source.value);
    } catch {
        report('请检查诊断工单 JSON 格式', true);
        return;
    }
    report('共同推断中…');
    try {
        const out = await api.run(input);
        latest = out;
        reportButton.disabled = false;
        drawReadout(out);
        drawCategories(out);
        report(`推断完成：${out.verdict_label}`);
    } catch (error) {
        report(error.message, true);
    }
}

document.querySelector('#diag-sample').addEventListener('click', async () => {
    report('载入试条工单…');
    try {
        const sample = await api.sample();
        source.value = JSON.stringify(sample, null, 2);
        report('已载入试条工单，可直接推断或改值复核');
    } catch (error) {
        report(error.message, true);
    }
});
document.querySelector('#diag-run').addEventListener('click', runDiagnosis);
reportButton.addEventListener('click', () => {
    if (latest) save('竖柱试印诊断报告.json', JSON.stringify(latest, null, 2));
});
