document.addEventListener('DOMContentLoaded', function () {
	document.querySelectorAll<HTMLElement>('.rss-post-list').forEach(function (list: HTMLElement) {
		list.addEventListener('click', async function (event: Event) {
			if ((event.target as HTMLElement).classList.contains('mark-read')) {
				let parent = (event.target as HTMLElement).parentElement;
				while (parent && !parent.classList.contains('rss-post')) {
					parent = parent.parentElement;
				}
				if (parent) {
					let a = parent.querySelector<HTMLAnchorElement>('a')!;
					let url = a.getAttribute('href');
					let r = `${url}&r=1`;
					await fetch(r);
					parent.classList.add('read');
				}
			}
		});
	});
}, {once: true});
