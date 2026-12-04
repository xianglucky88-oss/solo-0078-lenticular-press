export function client(path) {
    async function request(url, init) {
        const response = await fetch(url, init);
        const body = await response.json();
        if (!response.ok) throw new Error(body.error || `请求失败（${response.status}）`);
        return body;
    }
    const json = value => ({
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(value),
    });
    return {
        sample: () => request(`${path}/sample`),
        run: value => request(path, json(value)),
        calibrationSample: () => request(`${path}/calibration-sample`),
        calibrate: value => request(`${path}/calibrate`, json(value)),
    };
}
