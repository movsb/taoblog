document.addEventListener('DOMContentLoaded', () => {
	const query = new URLSearchParams(location.search).get('q');
	if (!query) return;
	document.querySelectorAll('form[data-search] input[name="q"]').forEach(input => {
		input.value = query;
		if (input.hasAttribute('data-search-focus')) input.focus();
	});
}, {once: true});
