const observer = document.querySelector('#observer');
const shift = document.querySelector('#shift');
const label = document.querySelector('#offset-value');

export function updateControls(input, output) {
    observer.replaceChildren(...output.metrics.shares.map((row, index) => new Option(row.name, index)));
    observer.value = input.observer;
    shift.value = input.offset;
    showOffset();
}

export function bindObserver(update) {
    shift.addEventListener('input', showOffset);
    for (const control of [observer, shift]) {
        control.addEventListener('change', () => {
            const settings = { observer: Number(observer.value), offset: Number(shift.value) };
            update(input => ({ ...input, ...settings }));
        });
    }
}

function showOffset() {
    label.textContent = Number(shift.value).toFixed(2);
}
