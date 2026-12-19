const icons = {
	plus: '<path d="M12 6v12M6 12h12"/>',
	edit: '<path d="m14.5 5.5 4 4M5 19l4-1 10-10a2.8 2.8 0 0 0-4-4L5 14Z"/>',
	file: '<rect x="5" y="3.5" width="14" height="17" rx="3"/><path d="M9 8h6M9 12h6M9 16h4"/>',
	folder: '<path d="M3.5 8V6a2 2 0 0 1 2-2h3a2 2 0 0 1 1.5.7l1.4 1.6a2 2 0 0 0 1.5.7h5.6a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2Z"/>',
	chevron: '<path d="m9 7 4.3 4.3a1 1 0 0 1 0 1.4L9 17"/>',
	lock: '<rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3"/>',
	editor: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="m9 9-3 3 3 3m6-6 3 3-3 3"/>',
	sidebar: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16"/>',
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
	let expandSearch = false;
	let composingSearch = false;
	let searchQuery = search.value.trim().toLocaleLowerCase();
	const panes = [];
	let selected = null;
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
		const heading = document.createElement('h2');
		heading.textContent = '从左侧选择文章，开始编辑';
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
		if (note) { Object.assign(note, post); }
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
			folder.open = true;
			collapsed.delete(Number(folder.dataset.category));
			const articleBounds = currentLink.getBoundingClientRect();
			const listBounds = tree.getBoundingClientRect();
			if (articleBounds.top < listBounds.top) { tree.scrollTop += articleBounds.top - listBounds.top; }
			else if (articleBounds.bottom > listBounds.bottom) { tree.scrollTop += articleBounds.bottom - listBounds.bottom; }
		}
	}
	function selectPane(pane, push = true) {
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
	}
	async function closePane(pane) {
		if (!await flushPane(pane)) { fail('内容尚未保存，请检查网络后重试。'); return; }
		const index = panes.indexOf(pane);
		if (index < 0) { return; }
		panes.splice(index, 1);
		pane.frame.remove();
		pane.tab.remove();
		if (selected === pane) {
			selectPane(panes[Math.min(index, panes.length - 1)] || null);
			if (!selected) { history.pushState(null, '', new URL('notes', window.location.href)); }
		}
	}
	function pinPane(pane) { pane.persistent = true; pane.tab.classList.remove('is-temporary'); }
	const openPane = async (href, push = true, persistent = false) => {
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
		const pane = { id, frame, tab, button, title, dirty, persistent };
		pane.ready = new Promise(resolve => frame.addEventListener('load', () => {
			const state = frame.contentWindow.TaoBlog;
			if (!state?.notebookEditor) { fail('文章加载失败，请关闭标签后重试。'); resolve(); return; }
			if (newNote) { state.notebookEditor.setNotebookViews(true, false); }
			pane.id = state.post_id;
			const post = state.posts[state.post_id];
			title.textContent = post.title || '未命名笔记';
			button.title = title.textContent;
			articleIcon.querySelector('svg').replaceWith(icon(articleIconName(post)));
			if (!notes.some(note => String(note.id) === String(post.id))) { notes.unshift({ ...post }); render(); }
			if (selected === pane) { selectPane(pane, push); }
			resolve();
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

	function render() {
		const scrollTop = tree.scrollTop;
		if (!searchQuery) {
			for (const folder of tree.querySelectorAll('details[data-category]')) {
				if (folder.open) { collapsed.delete(Number(folder.dataset.category)); }
				else { collapsed.add(Number(folder.dataset.category)); }
			}
		}
		tree.replaceChildren();
		const query = searchQuery;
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
				folder.append(link);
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
	editCategories.append(icon('edit'));
	editCategories.addEventListener('click', () => {
		const editing = editCategories.getAttribute('aria-pressed') !== 'true';
		editCategories.setAttribute('aria-pressed', String(editing));
		editCategories.title = editing ? '完成编辑分类' : '编辑分类';
		editCategories.setAttribute('aria-label', editCategories.title);
		document.querySelector('#notes-sidebar').classList.toggle('is-editing-categories', editing);
	});
	document.querySelector('#notes-new-category').addEventListener('click', async () => {
		const name = prompt('新分类名称')?.trim();
		if (!name) { return; }
		try {
			const category = await PostManagementAPI.createCategory({ name });
			categories.push(category);
			render();
		} catch (error) { fail(error); }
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
			async flush() {
				await navigationQueue;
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
	if (TaoBlog.post_id) { navigate(window.location.href, false).catch(fail); }
}
