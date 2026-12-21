document.addEventListener('DOMContentLoaded', () => {
	const query = new URLSearchParams(location.search).get('q');
	document.querySelectorAll('form[data-search] input[name="q"]').forEach(input => {
		if (!query) return;
		input.value = query;
		if (input.hasAttribute('data-search-focus')) input.focus();
	});

	let dialog, form, input, results;
	function createDialog() {
		if (dialog) return;
		const template = document.createElement('template');
		template.innerHTML = `<dialog data-search-dialog aria-label="站内搜索">
	<form data-search action="/search">
		<input type="search" name="q" placeholder="搜索" aria-label="搜索关键词" autofocus>
	</form>
	<ul data-search-results aria-live="polite" aria-label="搜索结果">
		<li>输入关键词搜索</li>
	</ul>
</dialog>`;
		dialog = template.content.firstElementChild;
		document.body.append(dialog);
		form = dialog.querySelector('form[data-search]');
		input = form.elements.q;
		input.value = query || '';
		results = dialog.querySelector('[data-search-results]');
		bindDialog();
	}
	let timer, request;

	function cancel() {
		clearTimeout(timer);
		request?.abort();
	}

	function message(text) {
		const li = document.createElement('li');
		li.textContent = text;
		results.replaceChildren(li);
	}

	// 只保留接口的关键词高亮，文章片段中的其他标签不进入页面。
	function appendText(parent, html) {
		const template = document.createElement('template');
		template.innerHTML = html;
		for (const node of template.content.childNodes) {
			if (node.nodeName === 'B' && node.classList.contains('highlight')) {
				const mark = document.createElement('mark');
				mark.textContent = node.textContent;
				parent.append(mark);
			} else {
				parent.append(node.textContent);
			}
		}
	}

	function item(post) {
		const li = document.createElement('li');
		const link = document.createElement('a');
		link.href = '/' + post.id + '/';
		appendText(link, post.title);
		const summary = document.createElement('small');
		appendText(summary, post.content);
		link.append(summary);
		li.append(link);
		return li;
	}

	async function search() {
		cancel();
		const term = input.value.trim();
		if (!term) return message('输入关键词搜索');
		request = new AbortController();
		const {signal} = request;
		message('正在搜索…');
		try {
			const response = await fetch('/v3/search/posts?' + new URLSearchParams({search: term}), {signal});
			if (!response.ok) throw new Error(response.status);
			const data = await response.json();
			if (signal.aborted) return;
			if (!data.initialized) return message('搜索引擎尚未完成初始化');
			if (!data.posts?.length) return message('没有搜索结果');
			results.replaceChildren(...data.posts.map(item));
			results.scrollTop = 0;
		} catch {
			if (!signal.aborted) message('搜索失败，请按回车重试');
		}
	}

	function bindDialog() {
		form.addEventListener('submit', event => {
			event.preventDefault();
			search();
		});
		function schedule(event) {
			cancel();
			if (event.isComposing) return;
			if (!input.value.trim()) return message('输入关键词搜索');
			timer = setTimeout(search, 1000);
		}
		input.addEventListener('input', schedule);
		input.addEventListener('compositionend', schedule);
		dialog.addEventListener('close', cancel);
		dialog.addEventListener('click', event => {
			if (event.target !== dialog) return;
			const rect = dialog.getBoundingClientRect();
			if (event.clientX < rect.left || event.clientX > rect.right ||
				event.clientY < rect.top || event.clientY > rect.bottom) dialog.close();
		});
	}

	document.querySelectorAll('[data-search-nav] a[href="/search"]').forEach(link => {
		link.setAttribute('aria-haspopup', 'dialog');
		link.addEventListener('click', event => {
			if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
			event.preventDefault();
			createDialog();
			dialog.showModal();
			input.select();
			if (input.value.trim()) search();
		});
	});
}, {once: true});
