class __TaoBlog {
	constructor() {
		this.posts = {};
		this.contentInitializers = [];
		this._contentCleanups = new WeakMap();
		this._contentNodes = new WeakMap();
	}
	contentNodes(root, selector, key) {
		return [...root.querySelectorAll(selector)].filter(node => {
			let keys = this._contentNodes.get(node);
			if (!keys) { keys = new Set(); this._contentNodes.set(node, keys); }
			if (keys.has(key)) { return false; }
			keys.add(key);
			return true;
		});
	}
	initializeContent(root = document) {
		this.disposeContent(root);
		const cleanups = [];
		for (const initialize of this.contentInitializers) {
			try {
				const cleanup = initialize(root);
				if (typeof cleanup === 'function') { cleanups.push(cleanup); }
			} catch (error) { console.error('正文初始化失败', error); }
		}
		this._contentCleanups.set(root, cleanups);
	}
	disposeContent(root) {
		for (const cleanup of this._contentCleanups.get(root) || []) { cleanup(); }
		this._contentCleanups.delete(root);
	}
}

var TaoBlog = window.TaoBlog = new __TaoBlog();

document.addEventListener('DOMContentLoaded', () => TaoBlog.initializeContent(document), { once: true });

TaoBlog.bindPostSort = function(table) {
	table?.addEventListener('click', event => {
		const key = event.target.closest('[data-sort]')?.dataset.sort;
		if (!key) return;
		const params = new URLSearchParams(location.search);
		const [column, order] = (params.get('sort') || 'id.desc').split('.');
		params.set('sort', key + (column === key && order === 'asc' ? '.desc' : '.asc'));
		location.search = params.toString();
	});
};

TaoBlog.bindTwitterPost = function(action, dialog) {
	if (!action || !dialog) return;
	const preview = dialog.querySelector('[data-twitter-preview]');
	const media = dialog.querySelector('[data-twitter-media]');
	const error = dialog.querySelector('[data-twitter-error]');
	const confirm = dialog.querySelector('[data-twitter-confirm]');
	const postID = action.dataset.twitterPostId;

	async function decode(rsp) {
		if (rsp.ok) return rsp.json();
		let message = await rsp.text();
		try { message = JSON.parse(message).message ?? message; } catch (_) {}
		throw new Error(message);
	}

	action.addEventListener('click', async event => {
		event.preventDefault();
		error.textContent = '';
		preview.value = '正在生成预览…';
		media.replaceChildren();
		confirm.disabled = true;
		dialog.showModal();
		try {
			const data = await decode(await fetch(`/v3/posts/${postID}:previewForTwitter`));
			preview.value = data.text ?? '';
			for (const src of data.media_urls ?? []) {
				const element = /\.(mp4|mov|webm)$/i.test(src)
					? document.createElement('video')
					: document.createElement('img');
				element.src = src;
				if (element.tagName === 'VIDEO') element.controls = true;
				media.append(element);
			}
			confirm.disabled = false;
		} catch (e) {
			preview.value = '';
			error.textContent = e.message;
		}
	});

	confirm.addEventListener('click', async () => {
		confirm.disabled = true;
		error.textContent = '';
		try {
			const data = await decode(await fetch(`/v3/posts/${postID}:publishToTwitter`, {
				method: 'POST',
				headers: {'Content-Type': 'application/json'},
				body: JSON.stringify({id: Number(postID)}),
			}));
			const link = document.createElement('a');
			link.href = data.url;
			link.target = '_blank';
			link.className = 'no-external';
			link.textContent = '推特';
			action.closest('[data-twitter-action]').replaceChildren(link);
			dialog.close();
		} catch (e) {
			error.textContent = e.message;
			confirm.disabled = false;
		}
	});
};
