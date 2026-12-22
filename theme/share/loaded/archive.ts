document.addEventListener('DOMContentLoaded', () => {
	document.querySelectorAll<HTMLElement>('[data-post-sort]').forEach((table: HTMLElement) => {
		table.addEventListener('click', (event: Event) => {
			const key = (event.target as HTMLElement).closest<HTMLElement>('[data-sort]')!?.dataset.sort;
			if (!key) return;
			const params = new URLSearchParams(location.search);
			const [column, order] = (params.get('sort') || 'id.desc').split('.');
			params.set('sort', key + (column === key && order === 'asc' ? '.desc' : '.asc'));
			location.search = params.toString();
		});
	});
}, {once: true});
