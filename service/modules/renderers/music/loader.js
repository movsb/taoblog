(() => {
	let loading = false;
	const append = (tag, url) => new Promise((resolve, reject) => {
		const element = document.createElement(tag);
		if (tag === 'link') { element.rel = 'stylesheet'; element.href = url; }
		else { element.src = url; element.async = true; }
		element.onload = resolve;
		element.onerror = () => { element.remove(); reject(new Error('Music resource unavailable')); };
		document.head.appendChild(element);
	});
	const load = async score => {
		if (loading) return;
		loading = true;
		const base = new URL('../', new URL(score.dataset.piano, location.href));
		try {
			await append('link', new URL('style.css', base));
			await append('script', new URL('script.js', base));
			observer.disconnect(); // The full player handles subsequent dynamic content.
		} catch {
			loading = false;
		}
	};
	const observer = new MutationObserver(records => {
		if (loading) return;
		for (const record of records) for (const node of record.addedNodes) {
			if (node.nodeType !== 1) continue;
			const score = node.matches('.music-score') ? node : node.querySelector('.music-score');
			if (score) { load(score); return; }
		}
	});
	observer.observe(document.documentElement, { childList: true, subtree: true });
	const score = document.querySelector('.music-score');
	if (score) load(score);
})();
