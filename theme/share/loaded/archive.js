document.addEventListener('DOMContentLoaded', () => {
	document.querySelectorAll('[data-post-sort]').forEach(table => {
		table.addEventListener('click', event => {
			const key = event.target.closest('[data-sort]')?.dataset.sort;
			if (!key) return;
			const params = new URLSearchParams(location.search);
			const [column, order] = (params.get('sort') || 'id.desc').split('.');
			params.set('sort', key + (column === key && order === 'asc' ? '.desc' : '.asc'));
			location.search = params.toString();
		});
	});
}, {once: true});
