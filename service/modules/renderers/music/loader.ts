(() => {
	let loading = false;
	const append = (url: any) => new Promise((resolve: (value: any) => void, reject: (reason?: any) => void) => {
		const element = document.createElement('script');
		element.src = url;
		element.async = true;
		element.onload = resolve;
		element.onerror = () => { element.remove(); reject(new Error('Music resource unavailable')); };
		document.head.appendChild(element);
	});
	const load = async (score: any) => {
		if (loading) return;
		loading = true;
		const base = new URL('../', new URL(score.dataset.piano, location.href));
		try {
			await append(new URL('script.js', base));
			observer.disconnect(); // The full player handles subsequent dynamic content.
		} catch {
			loading = false;
		}
	};
	const observer = new MutationObserver((records: MutationRecord[]) => {
		if (loading) return;
		for (const record of records) for (const node of record.addedNodes) {
			if (node.nodeType !== 1) continue;
			const score = (node as HTMLElement).matches('.music-score') ? node : (node as HTMLElement).querySelector<HTMLElement>('.music-score')!;
			if (score) { load(score); return; }
		}
	});
	observer.observe(document.documentElement, { childList: true, subtree: true });
	const score = document.querySelector<HTMLElement>('.music-score')!;
	if (score) load(score);
})();
