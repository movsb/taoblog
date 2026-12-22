const icons = {
	category: '<path d="M10 20H5.5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h3a2 2 0 0 1 1.5.7l1.4 1.6a2 2 0 0 0 1.5.7h5.6a2 2 0 0 1 2 2v1"/><circle cx="17" cy="17" r="3"/><path d="M17 12v2m0 6v2m5-5h-2m-6 0h-2m8.5-3.5-1.4 1.4m-4.2 4.2-1.4 1.4m7 0-1.4-1.4m-4.2-4.2-1.4-1.4"/>',
	plus: '<path d="M12 6v12M6 12h12"/>',
	edit: '<path d="m14.5 5.5 4 4M5 19l4-1 10-10a2.8 2.8 0 0 0-4-4L5 14Z"/>',
	file: '<rect x="5" y="3.5" width="14" height="17" rx="3"/><path d="M9 8h6M9 12h6M9 16h4"/>',
	folder: '<path d="M3.5 8V6a2 2 0 0 1 2-2h3a2 2 0 0 1 1.5.7l1.4 1.6a2 2 0 0 0 1.5.7h5.6a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2Z"/>',
	chevron: '<path d="m9 7 4.3 4.3a1 1 0 0 1 0 1.4L9 17"/>',
	lock: '<rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3"/>',
	editor: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="m9 9-3 3 3 3m6-6 3 3-3 3"/>',
	sidebar: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16"/>',
	recent: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l3 2"/>',
	close: '<path d="m8 8 8 8M16 8l-8 8"/>',
};

export function softenNotebookIcons() {
	const folder = document.querySelector('.open-file-manager svg');
	if (folder) { folder.innerHTML = icons.folder; }
	const diff = document.querySelector('.show-diff svg');
	if (diff) { diff.innerHTML = '<rect x="5" y="3.5" width="14" height="17" rx="3"/><path d="M9 9h6m-3-3v6m-3 4h6"/>'; }
}
function icon(name) {
	const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
	svg.setAttribute('viewBox', '0 0 24 24');
	svg.setAttribute('aria-hidden', 'true');
	svg.classList.add('notes-ui-icon');
	svg.innerHTML = icons[name];
	return svg;
}

export function articleIconName(post) { return post?.status === 'public' ? 'file' : 'lock'; }

export function internalNoteID(href, base, notes) {
	const url = new URL(href, base);
	if (url.origin !== new URL(base).origin) { return null; }
	const path = url.pathname.replace(/\/$/, '');
	const id = path === '/admin/notes' ? url.searchParams.get('id') : /^\/(\d+)$/.exec(path)?.[1];
	if (id && Number.isSafeInteger(Number(id)) && Number(id) > 0) { return Number(id); }
	return notes.find(note =>
		(note.link && new URL(note.link, base).pathname.replace(/\/$/, '') === path) ||
		(note.slug && `/${note.slug.replace(/^\/|\/$/g, '')}` === path))?.id ?? null;
}

export function noteTitle(source) {
	return source.split('\n').map(line => line.trim()).find(line => line)?.replace(/^#{1,6}\s+/, '') || '未命名笔记';
}

export function initNotebook() {
	const notes = TaoBlog.notes || [];
	const categories = TaoBlog.categories || [];
	const tree = document.querySelector('#notes-tree');
	const status = document.querySelector('#notes-status');
	const search = document.querySelector('#notes-search');
	const current = notes.find(note => String(note.id) === String(TaoBlog.post_id));
	const currentCategory = current ? Number(current.category || 0) : null;
	const collapsed = new Set([0, ...categories.map(category => Number(category.id))].filter(id => id !== currentCategory));
	let recent = (window.TaoBlogNativeWorkspace?.sort || localStorage.getItem('notebook-sort')) === 'recent';
	let managingCategories = false;
	let expandSearch = false;
	let composingSearch = false;
	let searchQuery = search.value.trim().toLocaleLowerCase();
	const panes = [];
	let recentPanes = [];
	let selected = null;
	const nativeWorkspace = window.webkit?.messageHandlers?.notebook;
	let restoringWorkspace = true;
	function saveWorkspace() {
		if (!nativeWorkspace || restoringWorkspace) { return; }
		const persistent = panes.filter(pane => pane.persistent && Number(pane.id) > 0);
		const active = persistent.includes(selected) ? selected : persistent.at(-1);
		nativeWorkspace.postMessage({ type: 'workspace', workspace: {
			version: 1,
			sort: recent ? 'recent' : 'category',
			tabs: persistent.map(pane => {
				const views = paneEditor(pane)?._notebookViews || pane.views || { editor: false, preview: true };
				return { id: Number(pane.id), editor: views.editor, preview: views.preview };
			}),
			selected: active ? Number(active.id) : null,
		} });
	}
	let serial = 0;
	const host = document.createElement('section');
	host.id = 'notes-panes';
	const tabs = document.createElement('div');
	tabs.id = 'notes-document-tabs';
	tabs.setAttribute('role', 'tablist');
	tabs.setAttribute('aria-label', '打开的文章');
	const bar = document.createElement('div');
	bar.id = 'notes-tabbar';
	const toolbar = document.querySelector('#main .editor-toolbar').cloneNode(true);
	toolbar.id = 'notes-article-toolbar';
	toolbar.inert = true;
	for (const [selector, target] of [
		['.open-file-manager', '.open-file-manager'],
		['.show-diff', '.show-diff'],
		['[popovertarget]', '[popovertarget]'],
	]) {
		const button = toolbar.querySelector(selector);
		button.removeAttribute('popovertarget');
		button.addEventListener('click', () => {
			const frame = selected?.frame;
			if (!frame) { return; }
			if (target === '[popovertarget]') {
				const panel = frame.contentDocument.getElementById('editor-settings');
				const anchor = button.getBoundingClientRect();
				const viewport = frame.getBoundingClientRect();
				panel.style.top = `${Math.max(4, anchor.bottom - viewport.top + 4)}px`;
				panel.style.right = `${Math.max(4, viewport.right - anchor.right)}px`;
			}
			frame.contentDocument.querySelector(`#main ${target}`)?.click();
		});
	}
	const preview = toolbar.querySelector('#toggle-preview');
	const editorToggle = document.createElement('label');
	editorToggle.className = 'icon-button preview-toggle';
	editorToggle.title = '显示编辑器';
	const editorCheckbox = document.createElement('input');
	editorCheckbox.type = 'checkbox';
	editorCheckbox.id = 'toggle-editor';
	editorCheckbox.setAttribute('aria-label', '显示编辑器');
	editorToggle.append(editorCheckbox, icon('editor'));
	toolbar.insertBefore(editorToggle, preview.closest('label'));
	const changeView = event => {
		if (!editorCheckbox.checked && !preview.checked) {
			if (event.target === editorCheckbox) { preview.checked = true; }
			else { editorCheckbox.checked = true; }
		}
		paneEditor(selected)?.setNotebookViews(editorCheckbox.checked, preview.checked);
		saveWorkspace();
	};
	editorCheckbox.addEventListener('change', changeView);
	preview.addEventListener('change', changeView);
	bar.append(tabs, toolbar);
	const contents = document.createElement('div');
	contents.id = 'notes-pane-contents';
	host.append(bar, contents);
	const sidebar = document.querySelector('#notes-sidebar');
	const mobile = window.matchMedia('(max-width: 700px)');
	const sidebarToggle = document.createElement('button');
	sidebarToggle.type = 'button';
	sidebarToggle.className = 'notes-icon notes-sidebar-toggle';
	sidebarToggle.setAttribute('aria-controls', 'notes-sidebar');
	sidebarToggle.append(icon('sidebar'));
	bar.prepend(sidebarToggle);
	const sidebarClose = document.createElement('button');
	sidebarClose.type = 'button';
	sidebarClose.className = 'notes-icon notes-mobile-close';
	sidebarClose.title = '收起侧栏';
	sidebarClose.setAttribute('aria-label', '收起侧栏');
	sidebarClose.append(icon('close'));
	sidebar.querySelector('header').append(sidebarClose);
	const backdrop = document.createElement('button');
	backdrop.type = 'button';
	backdrop.className = 'notes-sidebar-backdrop';
	backdrop.setAttribute('aria-label', '收起侧栏');
	document.body.append(backdrop);
	function setSidebar(open) {
		document.body.classList.toggle('notes-sidebar-collapsed', !open);
		sidebar.inert = !open;
		sidebarToggle.setAttribute('aria-expanded', String(open));
		sidebarToggle.title = open ? '收起侧栏' : '显示侧栏';
		sidebarToggle.setAttribute('aria-label', sidebarToggle.title);
		backdrop.hidden = !open || !mobile.matches;
	}
	sidebarToggle.addEventListener('click', () => setSidebar(sidebarToggle.getAttribute('aria-expanded') !== 'true'));
	sidebarClose.addEventListener('click', () => setSidebar(false));
	backdrop.addEventListener('click', () => setSidebar(false));
	mobile.addEventListener('change', () => setSidebar(!mobile.matches));
	document.addEventListener('keydown', event => { if (event.key === 'Escape' && mobile.matches) { setSidebar(false); } });
	setSidebar(!mobile.matches);
	document.querySelector('#main').replaceWith(host);
	const empty = document.querySelector('#notes-empty') || document.createElement('section');
	if (!empty.id) {
		empty.id = 'notes-empty';
		const heading = document.createElement('p');
		heading.textContent = '没有打开文档。';
		empty.append(heading);
	}
	contents.append(empty);
	const fail = error => { status.textContent = String(error); };
	const paneEditor = pane => pane?.frame.contentWindow?.TaoBlog?.notebookEditor;
	const flushPane = async pane => {
		await pane?.ready;
		const editor = paneEditor(pane);
		if (!pane) { return true; }
		if (!editor || !await editor.flushNotebook()) { return false; }
		// iframe 移除后不会再处理它的保存消息，关闭前同步最终文章信息。
		updatePost(pane, pane.frame.contentWindow.TaoBlog.posts[pane.id]);
		return true;
	};
	function updatePost(pane, post) {
		const note = notes.find(item => String(item.id) === String(post.id));
		const reordered = recent && note && note.modified !== post.modified;
		if (note) { Object.assign(note, post); }
		if (reordered) { render(); }
		pane.title.textContent = post.title || '未命名笔记';
		pane.button.title = pane.title.textContent;
		pane.tab.querySelector('.notes-tab-icon > svg').replaceWith(icon(articleIconName(post)));
		const link = [...tree.querySelectorAll('a[data-note-navigation]')].find(item => new URL(item.href).searchParams.get('id') === String(post.id));
		if (link) { link.querySelector('svg').replaceWith(icon(articleIconName(post))); link.querySelector('span').textContent = pane.title.textContent; link.title = pane.title.textContent; }
		if (selected === pane) { document.title = `${pane.title.textContent} · 笔记本`; }
	}
	const flush = async () => {
		for (const pane of panes) { if (!await flushPane(pane)) { return false; } }
		return true;
	};
	function syncSelection() {
		let currentLink = null;
		for (const link of tree.querySelectorAll('a[data-note-navigation]')) {
			const id = new URL(link.href).searchParams.get('id');
			if (selected && String(selected.id) === id) {
				link.setAttribute('aria-current', 'page');
				currentLink = link;
			}
			else { link.removeAttribute('aria-current'); }
		}
		if (currentLink) {
			const folder = currentLink.closest('details');
			if (folder) { folder.open = true; collapsed.delete(Number(folder.dataset.category)); }
			const articleBounds = currentLink.getBoundingClientRect();
			const listBounds = tree.getBoundingClientRect();
			if (articleBounds.top < listBounds.top) { tree.scrollTop += articleBounds.top - listBounds.top; }
			else if (articleBounds.bottom > listBounds.bottom) { tree.scrollTop += articleBounds.bottom - listBounds.bottom; }
		}
	}
	function selectPane(pane, push = true) {
		if (pane) { recentPanes = [pane, ...recentPanes.filter(item => item !== pane && panes.includes(item))]; }
		if (selected !== pane) {
			for (const item of panes) {
				const settings = item.frame.contentDocument?.getElementById('editor-settings');
				if (settings?.matches(':popover-open')) { settings.hidePopover(); }
			}
		}
		selected = pane;
		for (const item of panes) {
			item.frame.hidden = item !== pane;
			item.button.setAttribute('aria-selected', String(item === pane));
			item.button.tabIndex = item === pane ? 0 : -1;
		}
		if (pane) {
			const tabBounds = pane.tab.getBoundingClientRect();
			const stripBounds = tabs.getBoundingClientRect();
			if (tabBounds.left < stripBounds.left) { tabs.scrollLeft += tabBounds.left - stripBounds.left; }
			else if (tabBounds.right > stripBounds.right) { tabs.scrollLeft += tabBounds.right - stripBounds.right; }
		}
		if (empty) { empty.hidden = !!pane; }
		if (pane?.id) {
			TaoBlog.post_id = Number(pane.id);
			if (mobile.matches) { setSidebar(false); }
			const url = new URL('notes', window.location.href);
			url.searchParams.set('id', pane.id);
			if (push) { history.pushState(null, '', url); }
			document.title = `${pane.title.textContent} · 笔记本`;
		}
		toolbar.inert = !paneEditor(pane);
		toolbar.hidden = !pane;
		const views = paneEditor(pane)?._notebookViews;
		editorCheckbox.checked = views?.editor || false;
		preview.checked = views?.preview ?? true;
		syncSelection();
		saveWorkspace();
	}
	async function closePane(pane) {
		let saved = false;
		try { saved = await flushPane(pane); } catch {}
		if (!saved && !confirm(`“${pane.title.textContent}”无法确认已保存。是否不保存并关闭？\n未保存的修改将丢失。`)) { return; }
		removePane(pane);
	}
	function removePane(pane) {
		const index = panes.indexOf(pane);
		if (index < 0) { return; }
		panes.splice(index, 1);
		pane.frame.remove();
		pane.tab.remove();
		recentPanes = recentPanes.filter(item => item !== pane && panes.includes(item));
		saveWorkspace();
		if (selected === pane) {
			selectPane(recentPanes[0] || panes[Math.min(index, panes.length - 1)] || null);
			if (!selected) { history.pushState(null, '', new URL('notes', window.location.href)); }
		}
	}
	function pinPane(pane) { pane.persistent = true; pane.tab.classList.remove('is-temporary'); saveWorkspace(); }
	const openPane = async (href, push = true, persistent = false, views = null) => {
		const url = new URL(href, window.location.href);
		const newNote = url.searchParams.get('new') === '1';
		const id = url.searchParams.get('id');
		const existing = id && panes.find(pane => String(pane.id) === id);
		if (existing) { if (persistent) { pinPane(existing); } selectPane(existing, push); return; }
		persistent ||= url.searchParams.has('new');
		let temporary = !persistent && panes.find(pane => !pane.persistent);
		if (temporary && paneEditor(temporary)?._contentChanged) { pinPane(temporary); temporary = null; }
		if (temporary) {
			if (!await flushPane(temporary)) { fail('内容尚未保存，请检查网络后重试。'); return; }
			panes.splice(panes.indexOf(temporary), 1);
			temporary.frame.remove();
			temporary.tab.remove();
		}
		url.searchParams.set('pane', '1');
		const frame = document.createElement('iframe');
		frame.title = '文章编辑器';
		frame.id = `notes-pane-${++serial}`;
		frame.setAttribute('role', 'tabpanel');
		const tab = document.createElement('div');
		tab.className = 'notes-document-tab';
		tab.classList.toggle('is-temporary', !persistent);
		const button = document.createElement('button');
		button.type = 'button';
		button.setAttribute('role', 'tab');
		button.setAttribute('aria-controls', frame.id);
		button.id = `${frame.id}-tab`;
		frame.setAttribute('aria-labelledby', button.id);
		const title = document.createElement('span');
		title.className = 'notes-tab-title';
		title.textContent = notes.find(note => String(note.id) === id)?.title || '新建笔记';
		button.title = title.textContent;
		const dirty = document.createElement('span');
		dirty.className = 'notes-tab-dirty';
		dirty.hidden = true;
		dirty.title = '已保存';
		dirty.setAttribute('role', 'status');
		dirty.setAttribute('aria-label', '已保存');
		const articleIcon = document.createElement('span');
		articleIcon.className = 'notes-tab-icon';
		articleIcon.append(icon(articleIconName(notes.find(note => String(note.id) === id))), dirty);
		button.append(articleIcon, title);
		const close = document.createElement('button');
		close.type = 'button';
		close.className = 'notes-icon notes-tab-close';
		close.setAttribute('aria-label', '关闭文章');
		close.title = '关闭文章';
		close.append(icon('close'));
		tab.append(button, close);
		const pane = { id, frame, tab, button, title, dirty, persistent, views };
		pane.ready = new Promise(resolve => frame.addEventListener('load', () => {
			const state = frame.contentWindow.TaoBlog;
			if (!state?.notebookEditor) { fail('文章加载失败，请关闭标签后重试。'); resolve(false); return; }
			frame.contentDocument.addEventListener('click', event => {
				const link = event.target.closest('a[href]');
				if (!link || link.hasAttribute('download') || event.button !== 0) { return; }
				const href = link.getAttribute('href');
				if (!href || href.startsWith('#')) { return; }
				const id = internalNoteID(link.href, window.location.href, notes);
				if (id === null) { return; }
				if (new URL(link.href).hash && String(id) === String(pane.id)) { return; }
				event.preventDefault();
				event.stopImmediatePropagation();
				openLinkedArticle(id).catch(fail);
			}, true);
			if (views) { state.notebookEditor.setNotebookViews(views.editor, views.preview); }
			else if (newNote) { state.notebookEditor.setNotebookViews(true, false); }
			pane.id = state.post_id;
			const post = state.posts[state.post_id];
			title.textContent = post.title || '未命名笔记';
			button.title = title.textContent;
			articleIcon.querySelector('svg').replaceWith(icon(articleIconName(post)));
			if (post.type === 'post' && !notes.some(note => String(note.id) === String(post.id))) { notes.unshift({ ...post }); render(); }
			if (selected === pane) { selectPane(pane, push); }
			resolve(true);
		}, { once: true }));
		button.addEventListener('click', () => selectPane(pane));
		button.addEventListener('dblclick', () => pinPane(pane));
		close.addEventListener('click', () => closePane(pane).catch(fail));
		panes.push(pane);
		tabs.append(tab);
		frame.src = url.href;
		contents.append(frame);
		selectPane(pane, false);
		status.textContent = '';
	};

	let navigationQueue = Promise.resolve();
	const navigate = (...args) => {
		const pending = navigationQueue.then(() => openPane(...args));
		navigationQueue = pending.catch(() => {});
		return pending;
	};

	const contextMenu = document.createElement('div');
	for (const surface of [bar, tree]) {
		surface.addEventListener('mousedown', event => {
			if (event.button === 2) { event.preventDefault(); }
		});
	}
	contextMenu.id = 'notes-context-menu';
	contextMenu.tabIndex = -1;
	// 自动 popover 会把弹出菜单的同一次右键抬起当成外部点击。
	contextMenu.setAttribute('popover', 'manual');
	contextMenu.setAttribute('role', 'menu');
	contextMenu.setAttribute('aria-label', '笔记操作');
	document.body.append(contextMenu);
	const closeContextMenu = () => {
		if (contextMenu.matches(':popover-open')) { contextMenu.hidePopover(); }
	};
	document.addEventListener('pointerdown', event => {
		if (!contextMenu.contains(event.target)) { closeContextMenu(); }
	}, true);
	document.addEventListener('keydown', event => {
		if (event.key === 'Escape' && contextMenu.matches(':popover-open')) {
			event.preventDefault();
			event.stopImmediatePropagation();
			closeContextMenu();
		}
	}, true);
	contextMenu.addEventListener('contextmenu', event => event.preventDefault());
	contextMenu.addEventListener('pointerdown', event => {
		if (event.button === 0 && event.target.closest('button')) { event.preventDefault(); }
	});
	contextMenu.addEventListener('pointermove', () => {
		if (contextMenu.contains(document.activeElement) && document.activeElement !== contextMenu) {
			contextMenu.focus({ preventScroll: true });
		}
	});
	contextMenu.addEventListener('focusout', () => {
		queueMicrotask(() => { if (!contextMenu.contains(document.activeElement)) { closeContextMenu(); } });
	});
	window.addEventListener('blur', closeContextMenu);
	document.addEventListener('scroll', event => {
		if (!contextMenu.contains(event.target)) { closeContextMenu(); }
	}, true);
	contextMenu.addEventListener('keydown', event => {
		const buttons = [...contextMenu.querySelectorAll('button:not(:disabled)')];
		const index = buttons.indexOf(document.activeElement);
		if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key) && buttons.length) {
			event.preventDefault();
			const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : index < 0 ? (event.key === 'ArrowDown' ? 0 : buttons.length - 1) : (index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length;
			buttons[next].focus({ preventScroll: true });
		}
	});
	function showContextMenu(event, actions) {
		event.preventDefault();
		closeContextMenu();
		closeCategoryMenu();
		contextMenu.replaceChildren();
		for (const [label, action, disabled = false, destructive = false] of actions) {
			if (destructive && contextMenu.children.length) {
				const separator = document.createElement('div');
				separator.className = 'notes-menu-separator';
				separator.setAttribute('role', 'separator');
				contextMenu.append(separator);
			}
			const button = document.createElement('button');
			button.type = 'button';
			button.setAttribute('role', 'menuitem');
			button.textContent = label;
			button.disabled = disabled;
			button.classList.toggle('is-destructive', destructive);
			button.addEventListener('click', async () => {
				closeContextMenu();
				// 先绘制菜单关闭，再执行可能弹出确认框的操作。
				await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
				try { await action(); } catch (error) { fail(error); }
			});
			contextMenu.append(button);
		}
		if (!actions.length) { return; }
		contextMenu.style.left = '0px';
		contextMenu.style.top = '0px';
		contextMenu.showPopover();
		const bounds = contextMenu.getBoundingClientRect();
		contextMenu.style.left = `${Math.max(4, Math.min(event.clientX, window.innerWidth - bounds.width - 4))}px`;
		contextMenu.style.top = `${Math.max(4, Math.min(event.clientY, window.innerHeight - bounds.height - 4))}px`;
		contextMenu.focus({ preventScroll: true });
	}
	async function closePanes(items) {
		for (const pane of items) {
			if (!panes.includes(pane)) { continue; }
			await closePane(pane);
			if (panes.includes(pane)) { break; }
		}
	}
	const deletingNotes = new Set();
	async function deleteNote(id) {
		id = String(id);
		if (deletingNotes.has(id)) { return; }
		const pane = panes.find(item => String(item.id) === id);
		const note = notes.find(item => String(item.id) === id);
		const title = pane?.title.textContent || note?.title || '未命名笔记';
		if (!confirm(`确定删除文章“${title}”吗？\n文章及其附件将被永久删除，此操作无法撤销。`)) { return; }
		deletingNotes.add(id);
		if (pane) { pane.frame.inert = true; }
		try {
			const response = await fetch(`/v3/posts/${encodeURIComponent(id)}`, { method: 'DELETE' });
			if (!response.ok) { throw new Error(await response.text()); }
			const index = notes.findIndex(item => String(item.id) === id);
			if (index >= 0) { notes.splice(index, 1); }
			// 已确认永久删除，移除标签时不再触发自动保存。
			const opened = panes.find(item => String(item.id) === id);
			if (opened) { removePane(opened); }
			render();
			syncSelection();
			status.textContent = '';
		} finally {
			deletingNotes.delete(id);
			if (pane) { pane.frame.inert = false; }
		}
	}
	bar.addEventListener('contextmenu', event => {
		const pane = panes.find(item => item.tab.contains(event.target));
		const index = panes.indexOf(pane);
		showContextMenu(event, pane ? [
			['保持打开', () => pinPane(pane), pane.persistent],
			['关闭标签页', () => closePane(pane)],
			['关闭其他标签页', () => closePanes(panes.filter(item => item !== pane)), panes.length < 2],
			['关闭右侧标签页', () => closePanes(panes.slice(index + 1)), index === panes.length - 1],
			['关闭全部标签页', () => closePanes([...panes])],
			['删除文章', () => deleteNote(pane.id), !pane.id || deletingNotes.has(String(pane.id)), true],
		] : [['关闭全部标签页', () => closePanes([...panes]), !panes.length]]);
	});
	tree.addEventListener('contextmenu', event => {
		const link = event.target.closest('a[data-note-navigation]');
		if (link) {
			const id = new URL(link.href).searchParams.get('id');
			const pane = panes.find(item => String(item.id) === id);
			showContextMenu(event, [
				['打开文章', () => navigate(link.href, true, true)],
				['复制文章链接', () => navigator.clipboard.writeText(new URL(`/${id}/`, location.href).href)],
				['关闭标签页', () => closePane(pane), !pane],
				['删除文章', () => deleteNote(id), deletingNotes.has(id), true],
			]);
			return;
		}
		const folder = event.target.closest('details[data-category]');
		if (folder) {
			const rename = folder.querySelector('.notes-rename');
			showContextMenu(event, [
				['新建笔记', () => navigate(`notes?new=1&category=${encodeURIComponent(folder.dataset.category)}`)],
				...(rename ? [['重命名分类', () => rename.click()]] : []),
			]);
			return;
		}
		showContextMenu(event, [
			['新建笔记', () => navigate('notes?new=1')],
			['新建分类', () => newCategoryAction.click()],
		]);
	});

	const matchesSearch = note => (note.title || '未命名笔记').toLocaleLowerCase().includes(searchQuery);
	function noteLink(note) {
		const link = document.createElement('a');
		link.href = `notes?id=${encodeURIComponent(note.id)}`;
		const title = document.createElement('span');
		title.textContent = note.title || '未命名笔记';
		link.title = title.textContent;
		link.append(icon(articleIconName(note)), title);
		link.draggable = true;
		link.addEventListener('dragstart', event => event.dataTransfer.setData('application/x-taoblog-note', String(note.id)));
		link.dataset.noteNavigation = '';
		if (selected && String(note.id) === String(selected.id)) { link.setAttribute('aria-current', 'page'); }
		return link;
	}

	async function openLinkedArticle(id) {
		await navigate(`notes?id=${encodeURIComponent(id)}`, true, true);
		const pane = panes.find(item => String(item.id) === String(id));
		await pane?.ready;
		if (paneEditor(pane)) {
			paneEditor(pane).setNotebookViews(false, true);
			selectPane(pane);
		}
	}

	function render() {
		syncSort();
		const scrollTop = tree.scrollTop;
		if (!searchQuery) {
			for (const folder of tree.querySelectorAll('details[data-category]')) {
				if (folder.open) { collapsed.delete(Number(folder.dataset.category)); }
				else { collapsed.add(Number(folder.dataset.category)); }
			}
		}
		tree.replaceChildren();
		const query = searchQuery;
		if (recent && !managingCategories) {
			for (const note of notes.filter(matchesSearch).sort((a, b) => Number(b.modified || 0) - Number(a.modified || 0) || Number(b.id) - Number(a.id))) { tree.append(noteLink(note)); }
			if (!tree.children.length) { tree.textContent = '没有匹配的笔记'; }
			tree.scrollTop = scrollTop;
			return;
		}
		const groups = [{ id: 0, name: '未分类' }, ...categories];
		for (const category of groups) {
			const items = notes.filter(note => Number(note.category || 0) === Number(category.id) && (note.title || '未命名笔记').toLocaleLowerCase().includes(query));
			if (query && !items.length) { continue; }
			const folder = document.createElement('details');
			folder.dataset.category = category.id;
			folder.open = (!!query && expandSearch) || !collapsed.has(category.id);
			folder.addEventListener('toggle', () => {
				if (!folder.isConnected || query) { return; }
				if (folder.open) { collapsed.delete(category.id); }
				else { collapsed.add(category.id); }
			});
			const summary = document.createElement('summary');
			const chevron = icon('chevron');
			chevron.classList.add('notes-chevron');
			const name = document.createElement('span');
			name.className = 'notes-folder-name';
			name.textContent = category.name;
			const count = document.createElement('span');
			count.className = 'notes-count';
			count.textContent = items.length;
			const trailing = document.createElement('span');
			trailing.className = 'notes-folder-trailing';
			const actions = document.createElement('span');
			actions.className = 'notes-folder-actions';
			trailing.append(count, actions);
			summary.append(chevron, name, trailing);
			const create = document.createElement('button');
			create.type = 'button';
			create.className = 'notes-icon notes-create-note';
			create.title = `在${category.name}中新建笔记`;
			create.setAttribute('aria-label', create.title);
			create.append(icon('plus'));
			create.addEventListener('click', event => {
				event.preventDefault();
				navigate(`notes?new=1&category=${encodeURIComponent(category.id)}`).catch(fail);
			});
			actions.append(create);
			if (category.id) {
				const rename = document.createElement('button');
				rename.type = 'button';
				rename.className = 'notes-icon notes-rename';
				rename.title = '重命名分类';
				rename.append(icon('edit'));
				rename.setAttribute('aria-label', `重命名分类 ${category.name}`);
				rename.addEventListener('click', async event => {
					event.preventDefault();
					const value = prompt('分类名称', category.name)?.trim();
					if (!value || value === category.name) { return; }
					try {
						await PostManagementAPI.updateCategory(category.id, { category: { name: value }, update_name: true });
						category.name = value;

						render();
					} catch (error) { fail(error); }
				});
				actions.append(rename);
			}
			folder.append(summary);
			folder.addEventListener('dragover', event => {
				if (!event.dataTransfer.types.includes('application/x-taoblog-note')) { return; }
				event.preventDefault();
				summary.classList.add('notes-drop-target');
			});
			folder.addEventListener('dragleave', () => summary.classList.remove('notes-drop-target'));
			folder.addEventListener('drop', async event => {
				event.preventDefault();
				summary.classList.remove('notes-drop-target');
				const note = notes.find(item => String(item.id) === event.dataTransfer.getData('application/x-taoblog-note'));
				if (!note || Number(note.category || 0) === Number(category.id)) { return; }
				try {
					if (!await flush()) { throw new Error('内容尚未保存，请稍后重试。'); }
					const opened = panes.find(item => String(item.id) === String(note.id));
					const post = paneEditor(opened) ? opened.frame.contentWindow.TaoBlog.posts[note.id] : note;
					const response = await fetch(`/v3/posts/${post.id}`, {
						method: 'PATCH', headers: { 'Content-Type': 'application/json' },
						body: JSON.stringify({ post: { id: post.id, modified: post.modified, modified_timezone: post.modified_timezone, category: Number(category.id) }, update_mask: 'modifiedTimezone', update_category: true }),
					});
					if (!response.ok) { throw new Error(await response.text()); }
					const updated = await response.json();
					Object.assign(note, updated);
					const pane = panes.find(item => String(item.id) === String(note.id));
					if (paneEditor(pane)) { Object.assign(pane.frame.contentWindow.TaoBlog.posts[note.id], updated); }
					render();
				} catch (error) { fail(error); }
			});
			for (const note of items) {
				folder.append(noteLink(note));
			}
			if (!items.length) {
				const empty = document.createElement('p');
				empty.textContent = '暂无笔记';
				folder.append(empty);
			}
			tree.append(folder);
		}
		if (!tree.children.length) { tree.textContent = '没有匹配的笔记'; }
		tree.scrollTop = scrollTop;
	}

	const updateSearch = () => {
		const query = search.value.trim().toLocaleLowerCase();
		if (query === searchQuery) { return; }
		searchQuery = query;
		expandSearch = !!query;
		render();
	};
	search.addEventListener('compositionstart', () => { composingSearch = true; });
	search.addEventListener('compositionend', () => { composingSearch = false; updateSearch(); });
	search.addEventListener('input', event => {
		if (!composingSearch && !event.isComposing) { updateSearch(); }
	});
	document.querySelector('#notes-collapse-all').addEventListener('click', () => {
		expandSearch = false;
		for (const category of [{ id: 0 }, ...categories]) { collapsed.add(category.id); }
		for (const folder of tree.querySelectorAll('details')) { folder.open = false; }
	});
	document.addEventListener('click', event => {
		const link = event.target.closest('a[data-note-navigation]');
		if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) { return; }
		event.preventDefault();
		navigate(link.href).catch(fail);
	});
	document.addEventListener('dblclick', event => {
		const link = event.target.closest('a[data-note-navigation]');
		if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) { return; }
		event.preventDefault();
		navigate(link.href, true, true).catch(fail);
	});
	const editCategories = document.querySelector('#notes-edit-categories');
	editCategories.append(icon('category'));
	const categoryMenu = document.createElement('div');
	categoryMenu.id = 'notes-category-menu';
	categoryMenu.setAttribute('popover', 'auto');
	categoryMenu.setAttribute('aria-label', '分类管理');
	const editCategoryAction = document.createElement('button');
	editCategoryAction.type = 'button';
	editCategoryAction.textContent = '编辑分类';
	const newCategoryAction = document.createElement('button');
	newCategoryAction.type = 'button';
	newCategoryAction.textContent = '新建分类';
	categoryMenu.append(editCategoryAction, newCategoryAction);
	document.body.append(categoryMenu);
	// macOS 点击按钮未必转移焦点，保留菜单焦点直到 click 执行。
	categoryMenu.addEventListener('pointerdown', event => {
		if (event.button === 0 && event.target.closest('button')) { event.preventDefault(); }
	});
	const closeCategoryMenu = () => {
		if (categoryMenu.matches(':popover-open')) { categoryMenu.hidePopover(); }
	};
	categoryMenu.addEventListener('focusout', () => {
		queueMicrotask(() => {
			if (!categoryMenu.contains(document.activeElement) && document.activeElement !== editCategories) { closeCategoryMenu(); }
		});
	});
	categoryMenu.addEventListener('toggle', event => {
		if (event.newState === 'open') { editCategoryAction.focus(); }
	});
	window.addEventListener('blur', closeCategoryMenu);
	editCategories.setAttribute('popovertarget', categoryMenu.id);
	editCategories.addEventListener('click', () => {
		const bounds = editCategories.getBoundingClientRect();
		categoryMenu.style.top = `${bounds.bottom + 4}px`;
		categoryMenu.style.left = `${Math.max(4, Math.min(bounds.left, window.innerWidth - 144))}px`;
		editCategoryAction.textContent = managingCategories ? '取消编辑' : '编辑分类';
	});
	editCategoryAction.addEventListener('click', () => {
		categoryMenu.hidePopover();
		managingCategories = !managingCategories;
		editCategories.setAttribute('aria-pressed', String(managingCategories));
		sidebar.classList.toggle('is-editing-categories', managingCategories);
		render();
		syncSelection();
	});
	newCategoryAction.addEventListener('click', async () => {
		categoryMenu.hidePopover();
		// prompt 会阻塞渲染，先让关闭后的菜单完成一帧绘制。
		await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
		await createCategory();
	});
	async function createCategory() {
		const name = prompt('新分类名称')?.trim();
		if (!name) { return; }
		try {
			const category = await PostManagementAPI.createCategory({ name });
			categories.push(category);
			render();
		} catch (error) { fail(error); }
	}
	const sort = document.querySelector('#notes-sort');
	const collapse = document.querySelector('#notes-collapse-all');
	function syncSort() {
		sort.title = recent ? '按分类排序' : '按最近排序';
		sort.setAttribute('aria-label', sort.title);
		sort.replaceChildren(icon(recent ? 'folder' : 'recent'));
		collapse.hidden = recent && !managingCategories;
	}
	sort.addEventListener('click', () => {
		recent = !recent;
		localStorage.setItem('notebook-sort', recent ? 'recent' : 'category');
		saveWorkspace();
		managingCategories = false;
		sidebar.classList.remove('is-editing-categories');
		editCategories.setAttribute('aria-pressed', 'false');
		editCategories.title = '分类管理';
		editCategories.setAttribute('aria-label', editCategories.title);
		render();
		syncSelection();
	});
	window.addEventListener('message', event => {
		if (event.origin !== window.location.origin) { return; }
		const pane = panes.find(item => item.frame.contentWindow === event.source);
		if (!pane) { return; }
		if (event.data?.type === 'notebook-dirty' || event.data?.type === 'notebook-save-error') {
			const failed = event.data.type === 'notebook-save-error';
			if (event.data.dirty || failed) { pinPane(pane); }
			const label = failed ? '保存失败，请重试' : event.data.dirty ? '正在保存…' : '已保存';
			pane.dirty.hidden = !failed && !event.data.dirty;
			pane.dirty.textContent = failed ? '!' : event.data.dirty ? '•' : '';
			pane.dirty.title = label;
			pane.dirty.setAttribute('aria-label', label);
			pane.dirty.classList.toggle('save-failed', failed);
		}
		if (event.data?.type === 'notebook-saved') {
			updatePost(pane, event.data.post);
		}
	});
	window.addEventListener('popstate', () => {
		if (new URL(window.location.href).searchParams.has('id')) { navigate(window.location.href, false).catch(fail); }
		else { selectPane(null, false); }
	});
	document.addEventListener('keydown', async event => {
		if (event.isComposing || event.altKey || event.shiftKey || !(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 's') { return; }
		event.preventDefault();
		if (selected && !await flushPane(selected)) { fail('内容尚未保存，请检查网络后重试。'); }
	}, true);
	tabs.addEventListener('keydown', event => {
		if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) { return; }
		const index = panes.findIndex(pane => pane.button === document.activeElement);
		if (index < 0) { return; }
		event.preventDefault();
		const next = event.key === 'Home' ? 0 : event.key === 'End' ? panes.length - 1 : (index + (event.key === 'ArrowRight' ? 1 : -1) + panes.length) % panes.length;
		selectPane(panes[next]);
		panes[next].button.focus();
	});
	if (window.webkit?.messageHandlers?.notebook) {
		window.TaoBlogNotebook = {
			async openArticle(href) {
				const id = internalNoteID(href, window.location.href, notes);
				if (id === null) { return false; }
				if (new URL(href, window.location.href).hash && String(id) === String(selected?.id)) { return false; }
				await openLinkedArticle(id);
				return true;
			},
			async flush() {
				await navigationQueue;
				saveWorkspace();
				return flush();
			},
			async command(command) {
				switch (command) {
					case 'new': {
						const url = new URL('notes', window.location.href);
						url.searchParams.set('new', '1');
						const note = notes.find(note => String(note.id) === String(selected?.id));
						if (note?.category) { url.searchParams.set('category', note.category); }
						await navigate(url.href, true, true);
						break;
					}
					case 'close':
						if (!selected) { return false; }
						await closePane(selected);
						break;
					case 'search': setSidebar(true); search.focus(); search.select(); break;
					case 'sidebar': sidebarToggle.click(); break;
					default: return false;
				}
				return true;
			},
		};
	}
	render();
	async function restoreWorkspace() {
		const workspace = window.TaoBlogNativeWorkspace;
		try {
			if (nativeWorkspace && workspace?.version === 1 && Array.isArray(workspace.tabs)) {
				const seen = new Set();
				for (const tab of workspace.tabs) {
					if (!Number.isSafeInteger(tab.id) || tab.id <= 0 || seen.has(tab.id)) { continue; }
					seen.add(tab.id);
					const views = { editor: !!tab.editor, preview: !!tab.preview || !tab.editor };
					await navigate(`notes?id=${tab.id}`, false, true, views);
					const restored = panes.at(-1);
					if (restored && !await restored.ready) {
						panes.splice(panes.indexOf(restored), 1);
						restored.frame.remove();
						restored.tab.remove();
					}
				}
				selectPane(panes.find(pane => Number(pane.id) === workspace.selected) || panes.at(-1) || null, false);
				const url = new URL('notes', window.location.href);
				if (selected) { url.searchParams.set('id', selected.id); }
				history.replaceState(null, '', url);
			} else if (TaoBlog.post_id) { await navigate(window.location.href, false); }
		} finally {
			restoringWorkspace = false;
			saveWorkspace();
		}
	}
	restoreWorkspace().catch(fail);
}
