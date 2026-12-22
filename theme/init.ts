class __TaoBlog {
	[key: string]: any;
	declare posts: Record<string, any>;
	declare contentInitializers: Array<(root: ParentNode) => void | (() => void)>;
	declare _contentCleanups: WeakMap<ParentNode, Array<() => void>>;
	declare _contentNodes: WeakMap<Element, Set<string>>;

	constructor() {
		this.posts = {};
		this.contentInitializers = [];
		this._contentCleanups = new WeakMap();
		this._contentNodes = new WeakMap();
	}
	contentNodes<T extends Element = HTMLElement>(root: ParentNode, selector: string, key: string): T[] {
		return [...root.querySelectorAll<T>(selector)].filter((node: T) => {
			let keys = this._contentNodes.get(node);
			if (!keys) { keys = new Set(); this._contentNodes.set(node, keys); }
			if (keys.has(key)) { return false; }
			keys.add(key);
			return true;
		});
	}
	initializeContent(root: ParentNode = document) {
		this.disposeContent(root);
		const cleanups: any[] = [];
		for (const initialize of this.contentInitializers) {
			try {
				const cleanup = initialize(root);
				if (typeof cleanup === 'function') { cleanups.push(cleanup); }
			} catch (error: any) { console.error('正文初始化失败', error); }
		}
		this._contentCleanups.set(root, cleanups);
	}
	disposeContent(root: ParentNode) {
		for (const cleanup of this._contentCleanups.get(root) || []) { cleanup(); }
		this._contentCleanups.delete(root);
	}
}

var TaoBlog: __TaoBlog = window.TaoBlog = new __TaoBlog();

document.addEventListener('DOMContentLoaded', () => TaoBlog.initializeContent(document), { once: true });
