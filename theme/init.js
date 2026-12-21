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
