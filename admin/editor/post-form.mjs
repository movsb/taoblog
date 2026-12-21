import { FilesManager } from './files.mjs';
import { FileManagerDialog } from './file-manager.mjs';
import { TabsManager } from './tabs.mjs';
import { SlashMenu } from './slash-menu.mjs';

/** @import { FileItem } from './file-manager.mjs' */

// Suppress native dialog autofocus before a mobile select can open.
function showDialogWithoutAutofocus(dialog) {
	const inert = dialog.inert;
	dialog.inert = true;
	try {
		dialog.showModal();
	} finally {
		dialog.inert = inert;
	}
}

export class PostFormUI {
	constructor() {
		this._api = new PostManagementAPI();
		/** @type {HTMLFormElement} */
		this._form = document.querySelector('#main');
		/** @type {HTMLDivElement} */
		this._editorContainer = document.querySelector('#editor-container');
		this._draftRequests = Promise.resolve();
		this._draftDialog = document.querySelector('#post-draft');
		this._saveDialog = document.querySelector('#save-dialog');
		this._draftStatus = document.querySelector('#post-draft-status');
		this._savingPost = false;
		this._previewRequestID = 0;
		this._sourceVersion = 0;
		this._draftTime = Date.now();
		/** @type {HTMLInputElement} */
		this._files = this._form.querySelector('#files');
		/** @type {HTMLButtonElement} */
		this._time = this._form.elements['time'];
		this._users = [];
		this._contentChanged = false;

		/** @type {string[]} */
		this._pathsInUse = [];

		this._fileManager = new FileManagerDialog({
			onInsert: (selected) => {  this._handleInsertFiles(selected); },
			onRetryUploadFile: async (fi) => {
				fi.error('');
				await this.uploadFile(fi.file, fi.options);
			},
			onDelete: async (selected) => {
				selected.forEach(async fi => {
					const path = fi.spec.path;
					console.log('删除文件：', path);
					try {
						await new FilesManager(TaoBlog.post_id).delete(path);
					} catch(e) {
						if (!(e instanceof Error && e.cause instanceof Response && e.cause.status == 404)) {
							alert('文件删除失败：' + e);
							return;
						}
					}
					this._fileManager.removeFile(fi);
					this._tabManager.close(path);
				});
				this._fileManager.clearSelection();
			},
			onChooseFiles: () => { this._files.click(); },
			onCreateFile: async (type, path, data) => {
				const file = new File([data], path, {
					type: type,
					lastModified: Date.now(),
				});
				const spec = await this.uploadFile(file, {
					keepPos: true,
					showError: true,
				});
				if (typeof spec === 'boolean') {
					if (!spec) {
						this._fileManager.removeFileByPath(path);
						return false;
					}
				}
				this._tabManager.open(path);
				return true;
			},
			onEditFile: async (path) => {
				console.log('编辑：' + path);
				await this._tabManager.open(path);
				this._fileManager.close();
			},
			onRefreshList: async () => {
				this._refreshFileList();
			},
			onShowUnused: b => {
				this._fileManager.filterItems(fi => {
					const path = fi.spec.path;
					if(!b) return true;
					return !this._pathsInUse.includes(path);
				});
			},
		});

		this._tabManager = new TabsManager({
			onClose: (tab) => {
				if(tab.name == '文章') {
					console.log('“文章”不能被关闭。');
					return;
				}
				this._tabManager.close(tab.name);
				this._tabManager.open('文章');
			},
			getFile: async (path) => {
				const fm = new FilesManager(TaoBlog.post_id);
				const list = await fm.list();
				const spec = list.find(s => s.path == path);
				const data = await fm.get(path);
				return new File([data], spec.path, {
					lastModified: spec.time,
				});
			},
			/**
			 *
			 * @param {File[]} files
			 * @returns {Promise<boolean>}
			 */
			saveFiles: async (files) => {
				try {
					const fm = new FilesManager(TaoBlog.post_id);
					const promises = [];
					files.forEach(file => {
						const spec = fm.create(file, {}, ()=>{}, {});
						promises.push(spec);
					});
					const specs = await Promise.all(promises);
					console.log('文件更新成功：', specs);
				} catch(e) {
					alert('文件更新失败：' + e);
					return false;
				}
				try {
					await this.updatePreview(this.source);
					console.log('预览更新成功');
					return true;
				} catch(e) {
					alert('预览更新失败：' + e);
					return false;
				}
			},
		})

		this._tabManager.open('文章');

		document.querySelector('#geo_modify').addEventListener('click', (e)=> {
			e.preventDefault();
			navigator.geolocation.getCurrentPosition(
				(p)=> {
					const precision = 1e7;
					const longitude = Math.round(p.coords.longitude * precision) / precision;
					const latitude = Math.round(p.coords.latitude * precision) / precision;
					// 按 GeoJSON 来，经度在前，纬度在后。
					const s = `${longitude},${latitude}`;
					console.log('位置：', s);
					/** @type {HTMLInputElement} */
					const loc = document.querySelector('#geo_location');
					const empty = loc.value.length == 0;
					loc.value = s;
					if(empty) { this._form['geo_private'].checked = true; }
					const pg = document.querySelector('p.geo');
					pg.classList.remove('no-data');
					this.updateGeoLocations(latitude, longitude);
				},
				()=> {
					alert('获取位置失败。');
				},
				{
					enableHighAccuracy: true,
				},
			);
		});

		let geoInputDebounceTimer = undefined;
		this._form['geo_location'].addEventListener('input', ()=> {
			clearTimeout(geoInputDebounceTimer);
			geoInputDebounceTimer = setTimeout(async ()=> {
				try {
					const geo = this.geo;
					await this.updateGeoLocations(geo.latitude, geo.longitude);
				} catch(e) {
					console.log('获取地理位置失败：' + e);
					return;
				}
			}, 500);
		});

		this.elemSetACL.addEventListener('click', (e)=>{
			e.stopPropagation();
			e.preventDefault();

			const dialog = this.elemACLDialog;
			dialog.showModal();
		});
		this.elemACLDialog.querySelector('button').addEventListener('click', (e)=> {
			e.stopPropagation();
			e.preventDefault();
			this.elemACLDialog.close();
		})

		this.checkBoxTogglePreview.addEventListener('click', e=>{
			this.showPreview(e.target.checked);
		});
		this.checkBoxWrap.addEventListener('click', e=>{
			this.setWrap(e.target.checked);
		});
		this._form.querySelector('.show-diff').addEventListener('click', () => {
			this.showDiff();
		})
		this.elemIndent.addEventListener('click', ()=>{
			this.setAutoIndent(this.autoIndent);
		})

		window.addEventListener('beforeunload', (e)=>{ return this.beforeUnload(e); });

		this._bindCategoryMenu();

		const currentPost = TaoBlog.posts[TaoBlog.post_id];
		console.log(currentPost);
		if(currentPost.source_type == 'markdown') {
			if (typeof TinyMDE != 'undefined') {
				this.editor = new TinyMDE.Editor({
					element: this._editorContainer,
					textarea: this._editorContainer.querySelector('textarea'),
				});

				this.editor.addEventListener('selection', obj => {
					this.editor.__selection = obj;
				});
			} else {
				const editor = this._editorContainer.querySelector('textarea[name=source]');
				editor.style.display = 'block';
			}
		} else {
			const editor = this._editorContainer.querySelector('textarea[name=source]');
			editor.style.display = 'block';
		}

		this._form.querySelector('.open-file-manager').addEventListener('click', () => this.showFileManager());
		if (currentPost.source_type === 'markdown') {
			this._slashMenu = new SlashMenu(this._editorContainer, this.editor, this.elemSource);
		}

		this._previewRendering = {};
		for (const input of this._form.querySelectorAll('[data-preview-render]')) {
			const kind = input.dataset.previewRender;
			const key = `editor-config-render-${kind}`;
			input.checked = localStorage.getItem(key) === '1';
			this._previewRendering[`render_${kind}`] = input.checked;
			input.addEventListener('change', () => {
				localStorage.setItem(key, input.checked ? '1' : '0');
				this._previewRendering[`render_${kind}`] = input.checked;
				this.updatePreview(this.source);
			});
		}

		const showPreview = TaoBlog.notebook || localStorage.getItem('editor-config-show-preview') != '0';
		this.checkBoxTogglePreview.checked = showPreview;
		if (TaoBlog.notebook) { this.setNotebookViews(false, true); }
		else { this.showPreview(showPreview); }

		const setWrap = localStorage.getItem('editor-config-wrap') != '0';
		this.checkBoxWrap.checked = setWrap;
		this.setWrap(setWrap);

		this.sourceChanged(this._handleSourceChanged);

		this._refreshFileList();

		this._files.addEventListener('change', async (e)=>{
			this._handleSelectFiles(this._files.files);
		});

		this._bindSubmit();

		// 这行代码用于允许接收 drop 事件。
		// [HTML Drag and Drop API - Web APIs | MDN](https://developer.mozilla.org/en-US/docs/Web/API/HTML_Drag_and_Drop_API#drop_target)
		document.addEventListener('dragover', e => e.preventDefault());
		document.addEventListener('drop', e => {
			e.preventDefault();
			this._handleSelectFiles(e.dataTransfer.files);
		});

		this._form.elements['time'].addEventListener('click', e => {
			e.preventDefault();
			e.stopPropagation();

			/** @type {HTMLButtonElement} */
			const btn = e.target;
			const tvz = this._getTime();
			new DateTimePicker(btn, tvz.time, tvz.zone, ({unix, timezone})=>{
				this._setTime(new TimeWithZone(unix, timezone));
			});
		});
	}

	async flushNotebook() {
		if (this._isComposing) { return false; }
		// 每次保存都使用上一次响应中的 modified，避免自己的请求相互冲突。
		this._notebookRequests = (this._notebookRequests || Promise.resolve()).then(async () => {
			if (this._isComposing || !this._contentChanged) { return; }
			const post = TaoBlog.posts[TaoBlog.post_id];
			const source = this.source;
			const version = this._sourceVersion;
			try {
				const response = await fetch(`/v3/posts/${post.id}`, {
					method: 'PATCH', headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({
						post: { id: post.id, modified: post.modified, source, source_type: post.source_type, modified_timezone: TimeWithZone.getTimezone() },
						update_mask: 'source,sourceType,modifiedTimezone',
					}),
				});
				if (!response.ok) {
					let message = await response.text();
					try { message = JSON.parse(message).message || message; } catch {}
					throw new Error(message || `请求失败（${response.status}）`);
				}
				const updated = await response.json();
				Object.assign(post, updated);
				if (version === this._sourceVersion && source === this.source) { this._setContentChanged(false); }
				this._draftStatus.hidden = true;
				document.querySelector('#notes-title').textContent = post.title || '未命名笔记';
				if (TaoBlog.notebookPane) { window.parent.postMessage({ type: 'notebook-saved', post: { ...post } }, window.location.origin); }
			} catch (error) {
				document.querySelector('#notes-save-status').textContent = '保存失败，请重试';
				if (TaoBlog.notebookPane) { window.parent.postMessage({ type: 'notebook-save-error', id: TaoBlog.post_id }, window.location.origin); }
				this._draftStatus.textContent = '自动保存失败：' + (error.message || String(error));
				this._draftStatus.hidden = false;
			}
		});
		await this._notebookRequests;
		return !this._isComposing && !this._contentChanged;
	}

	_handleSourceChanged = (content) => {
		if (this._isComposing) { return; }
		if (TaoBlog.notebook) {
			this.flushNotebook().then(() => this.updatePreview(this.source));
			return;
		}
		this._draftRequests = this._draftRequests.then(() => {
			if (this._isComposing || this._savingPost || this._draftDialog.open || content !== this.source) { return; }
			return this.updatePreview(content, true);
		});
	}

	showDraftRecovery(draft) {
		if (!draft?.saved_at) { return; }

		const dialog = this._draftDialog;
		const time = dialog.querySelector('time');
		const savedAt = new Date(Number(draft.saved_at));
		time.dateTime = savedAt.toISOString();
		dialog.querySelector('pre').innerHTML = draft.diff ?? '';

		const restore = dialog.querySelector('[name=restore]');
		const discard = dialog.querySelector('[name=discard]');
		dialog.addEventListener('cancel', event => event.preventDefault());
		dialog.addEventListener('keydown', event => {
			if (event.key !== 'Escape') { return; }
			event.preventDefault();
			event.stopPropagation();
		});
		restore.addEventListener('click', () => {
			const source = draft.source ?? '';
			if (this.editor) {
				this.editor.setContent(source);
			} else {
				this.elemSource.value = source;
			}
			this._setContentChanged(true);
			dialog.close();
			this.updatePreview(this.source);
		});
		discard.addEventListener('click', async () => {
			restore.disabled = discard.disabled = true;
			const error = dialog.querySelector('[role=alert]');
			error.textContent = '';
			try {
				await PostManagementAPI.discardPostDraft(TaoBlog.post_id);
				dialog.close();
			} catch (e) {
				error.textContent = '丢弃草稿失败：' + e;
				restore.disabled = discard.disabled = false;
			}
		});
		dialog.showModal();
		dialog.querySelector(':focus')?.blur();
	}

	initFrom(p) {
		this._setTime(new TimeWithZone(p.date, p.date_timezone));
		this.status = p.status;
		this.type = p.type;
		if (p.metas && p.metas.geo) {
			this.geo = p.metas.geo;
		}
		this.autoIndent = !!p.metas.text_indent;
		this.top = p.top;
		this.users = p.user_perms || [];
	}

	_setContentChanged(b) {
		if (b) {
			this._sourceVersion++;
			this._draftTime = Date.now();
		}
		this._contentChanged = b;
		if (TaoBlog.notebook) {
			document.querySelector('#notes-save-status').textContent = b ? '正在保存…' : '已保存';
			if (TaoBlog.notebookPane) { window.parent.postMessage({ type: 'notebook-dirty', id: TaoBlog.post_id, dirty: b }, window.location.origin); }
		}
	}

	_bindCategoryMenu() {
		const trigger = this.elemCategory;
		const menu = this._saveDialog.querySelector('#category-menu');
		const options = menu.querySelector('.category-options');
		const dialog = this.elemNewCatDialog;
		const form = dialog.querySelector('form');
		let selected;
		function select(option) {
			selected?.setAttribute('aria-checked', 'false');
			selected = option;
			selected.setAttribute('aria-checked', 'true');
			trigger.value = option.value;
			trigger.querySelector('span').textContent = option.textContent;
		}
		for (const option of options.children) {
			option.setAttribute('aria-checked', 'false');
			if (option.value === trigger.value) { selected = option; }
		}
		select(selected || options.firstElementChild);

		function position() {
			const rect = trigger.getBoundingClientRect();
			const below = window.innerHeight - rect.bottom;
			const above = below < 260 && rect.top > below;
			menu.style.width = rect.width + 'px';
			menu.style.left = rect.left + 'px';
			menu.style.top = above ? 'auto' : rect.bottom + 4 + 'px';
			menu.style.bottom = above ? window.innerHeight - rect.top + 4 + 'px' : 'auto';
			menu.style.maxHeight = Math.min(320, (above ? rect.top : below) - 12) + 'px';
		}
		trigger.addEventListener('click', position);
		trigger.addEventListener('keydown', event => {
			if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
				event.preventDefault();
				trigger.click();
			}
		});
		menu.addEventListener('toggle', event => {
			if (event.newState === 'open') {
				window.addEventListener('resize', position);
				this._saveDialog.addEventListener('scroll', position);
				selected.focus();
			} else {
				window.removeEventListener('resize', position);
				this._saveDialog.removeEventListener('scroll', position);
			}
		});
		menu.addEventListener('keydown', event => {
			if (event.key === 'Tab') { menu.hidePopover(); return; }
			const items = [...menu.querySelectorAll('button')];
			const index = items.indexOf(event.target);
			const next = {
				ArrowDown: (index + 1) % items.length,
				ArrowUp: (index + items.length - 1) % items.length,
				Home: 0,
				End: items.length - 1,
			}[event.key];
			if (next === undefined) { return; }
			event.preventDefault();
			items[next].focus();
		});
		menu.addEventListener('click', event => {
			const item = event.target.closest('button');
			if (!item) { return; }
			menu.hidePopover();
			trigger.focus();
			if (options.contains(item)) {
				select(item);
			} else {
				form.reset();
				dialog.showModal();
			}
		});
		dialog.querySelector('.cancel').addEventListener('click', () => dialog.close());
		form.addEventListener('submit', async event => {
			event.preventDefault();
			const submit = form.querySelector('[type=submit]');
			if (submit.disabled) { return; }
			submit.disabled = true;
			try {
				const cat = await PostManagementAPI.createCategory({
					name: form.elements.namedItem('name').value.trim(),
				});
				const option = options.firstElementChild.cloneNode(false);
				option.value = cat.id;
				option.textContent = cat.name;
				option.setAttribute('aria-checked', 'false');
				options.append(option);
				if (dialog.open) {
					select(option);
					dialog.close();
				}
			} catch (error) {
				alert('创建分类失败：' + error);
			} finally {
				submit.disabled = false;
			}
		});
	}

	_bindSubmit() {
		const submit = this._form.querySelector('input[type=submit]');
		this._form.querySelector('#open-save-dialog')?.addEventListener('click', () => this.triggerSubmit());
		this._form.querySelector('#cancel-save').addEventListener('click', () => this._saveDialog.close());
		this._form.addEventListener('submit', async e => {
			e.preventDefault();
			e.stopPropagation();
			if (TaoBlog.notebook) { await this.flushNotebook(); return; }
			if (submit.disabled || this._draftDialog.open) { return; }
			if (!this._saveDialog.open || e.submitter !== submit) {
				await this.triggerSubmit();
				return;
			}
			if (!this._form.reportValidity()) { return; }
			await this._handleSubmit(submit);
		});
	}

	/**
	 * @param {HTMLInputElement} submitButton
	 */
	async _handleSubmit(submitButton) {
		try {
			submitButton.disabled = true;
			this._savingPost = true;
			this._form.inert = true;
			this._previewRequestID++;
			await this._updatePost();
			this._setContentChanged(false);
			window.location = `/${TaoBlog.post_id}/`;
		} catch(e) {
			submitButton.disabled = false;
			this._savingPost = false;
			this._form.inert = false;
			alert('更新失败：' + e);
		}
	}

	/**
	 * 快捷键触发的保存按钮。
	 */
	async triggerSubmit() {
		/** @type {HTMLInputElement} */
		const submit = this._form.querySelector('input[type=submit]');
		if(submit.disabled || this._draftDialog.open) { return; }

		if (!this._saveDialog.open) { showDialogWithoutAutofocus(this._saveDialog); }
	}

	async _updatePost() {
		let p = TaoBlog.posts[TaoBlog.post_id];
		p.metas.geo = this.geo;
		p.metas.toc = !!+this.toc;
		p.metas.text_indent = this.autoIndent;

		const newPost = {
			id: TaoBlog.post_id,
			date: this._getTime().time,
			date_timezone: this._getTime().zone,
			modified: p.modified,
			modified_timezone: TimeWithZone.getTimezone(),
			type: this.type,
			status: this.status,
			source: this.source,
			source_type: p.source_type,
			metas: p.metas,
			top: this.top,
			category: +this.elemCategory.value,
		};

		return await this._api.updatePost(
			newPost,
			{
				users: this.usersForRequest,
				send_user_notify: this._form['send-user-notify'].checked,
			},
		);
	}

	async _refreshFileList() {
		try {
			const fm = new FilesManager(TaoBlog.post_id);
			const list = await fm.list();
			this._fileManager.files = list;
		} catch(e) {
			alert('获取文件列表失败：' + e);
		}
	}

	/**
	 *
	 * @param {File[]} files
	 * @returns
	 */
	async _handleSelectFiles(files) {
		if (files.length <= 0) { return; }

		// 提示是否需要保留图片位置信息。
		let haveImageFiles = Array.from(files).some(f => /^image\//.test(f.type));
		let keepPos = haveImageFiles && confirm('保留图片的位置信息（如果有）？');

		Array.from(files).forEach(async f => {
			return await this.uploadFile(f, { keepPos });
		});
	}

	/**
	 *
	 * @param {NodeListOf<FileItem>} selected
	 */
	_handleInsertFiles(selected) {
		// 一次性插入，避免多次插入时多次改变选区焦点导致插入位置/覆盖错误。
		let insertion = '';
		selected.forEach(fi => { insertion += fi.getInsertionText(); });
		if (this.editor) {
			this.editor.paste(insertion,
				this.editor.__selection?.anchor,
				this.editor.__selection?.focus,
			);
		} else {
			// TODO 插入到选中位置。
			this.elemSource.value += insertion;
		}
		this._fileManager.clearSelection();
	}

	showFileManager() {
		this._fileManager.show();
	}

	/**
	 *
	 * @param {string} content
	 * @param {boolean} saveDraft
	 */
	async updatePreview(content, saveDraft = false) {
		if (this._isComposing || this._savingPost) { return; }
		const id = TaoBlog.post_id;
		const post = TaoBlog.posts[id];
		const requestID = ++this._previewRequestID;
		const sourceVersion = this._sourceVersion;
		const isCurrentSource = () => sourceVersion === this._sourceVersion && content === this.source;
		const isCurrentPreview = () => requestID === this._previewRequestID && isCurrentSource();

		try {
			const rsp = await PostManagementAPI.previewPost(
				id, post.source_type, content,
				saveDraft, post.modified, this._draftTime,
				this._notebookViews?.preview && !this._notebookViews.editor
					? { render_video: true, render_iframe: true, render_mxl: true }
					: this._previewRendering,
			);
			if (this._savingPost || requestID !== this._previewRequestID) { return; }
			if (saveDraft) {
				this._draftStatus.hidden = true;
			}

			// 新请求或新输入都能使旧响应失效，包括尚处于防抖等待中的输入。
			if (!isCurrentPreview()) { return; }
			if (rsp.preview_error) {
				this.setPreview(rsp.preview_error, false);
				return;
			}
			this.setPreview(rsp.html, true);
			this.setDiff(rsp.diff);
			this._updateReferencedFiles(rsp.paths || []);
			this._pathsInUse = rsp.paths || [];
			this._fileManager.updateUsedFilesList();
		} catch (e) {
			if (this._savingPost || requestID !== this._previewRequestID) { return; }
			if (saveDraft) {
				this._draftStatus.textContent = '草稿自动保存失败：' + e;
				this._draftStatus.hidden = false;
			}
			if (isCurrentPreview()) { this.setPreview(e, false); }
		}
	};

	/**
	 *
	 * @param {string[]} paths
	 */
	_updateReferencedFiles(paths) {
		const buttonsParent = document.querySelector('#command-container');
		buttonsParent.querySelectorAll('.file').forEach(b => b.remove());

		// note: 路径是有重复的，需要手动去重
		[...new Set(paths)].forEach(path => {
			if(path.endsWith('.table')) {
				const btn = document.createElement('button');
				btn.type = 'button';
				btn.textContent = `编辑表格：${path}`;
				btn.addEventListener('click', ()=>{
					this._tabManager.open(path);
				});
				btn.classList.add('file');
				buttonsParent.appendChild(btn);
			}
			if(path.endsWith('.drawio')) {
				const btn = document.createElement('button');
				btn.type = 'button';
				btn.textContent = `编辑绘图：${path}`;
				btn.addEventListener('click', ()=>{
					this._tabManager.open(path);
				});
				btn.classList.add('file');
				buttonsParent.appendChild(btn);
			}
			if(path.endsWith('.tldraw')) {
				const btn = document.createElement('button');
				btn.type = 'button';
				btn.textContent = `编辑绘图：${path}`;
				btn.addEventListener('click', ()=>{
					this._tabManager.open(path);
				});
				btn.classList.add('file');
				buttonsParent.appendChild(btn);
			}
		});
	}

	get elemSource()    { return this._form['source'];  }
	get elemTime()      { return this._form['time'];    }
	get elemPreviewContainer()  { return this._form.querySelector('#preview-container'); }
	get elemDiffContainer()     { return document.querySelector('#diff-container'); }
	get elemType()      { return this._form['type'];    }
	get elemStatus()    { return this._form['status'];  }
	get elemSetACL()    { return this._form['set-acl']; }
	get elemACLDialog() { return this._form.querySelector("[name='set-acl-dialog']"); }
	get checkBoxTogglePreview()     { return this._form.querySelector('#toggle-preview'); }
	get checkBoxWrap()              { return this._form.querySelector('#toggle-wrap'); }
	get elemToc()       { return this._form['toc'];     }
	get elemTop()       { return this._form['top'];     }
	get elemIndent()    { return this._form['auto-indent']; }
	get elemCategory()  { return this._form['category']; }
	get elemNewCatDialog() { return document.body.querySelector('[name=new-category-dialog]'); }

	get geo() {
		const private_ = this._form['geo_private'].checked;
		const values = this._form['geo_location'].value.trim().split(',');
		if (values.length == 1 && values[0] == '') {
			return {
				name: '',
				longitude: 0,
				latitude: 0,
				'private': private_,
			};
		}
		if (values.length != 2) {
			throw new Error('坐标值格式错误。');
		}
		if (values[0]=='' || values[1]=='') {
			throw new Error('坐标值格式错误。');
		}
		const longitude = parseFloat(values[0]);
		const latitude = parseFloat(values[1]);

		return {
			name: this._form['geo_name'].value,
			longitude: longitude,
			latitude: latitude,
			'private': private_,
		};
	}
	set geo(g) {
		if (!g) { return; }
		this._form['geo_name'].value = g.name ?? '';
		// 按 GeoJSON 来，经度在前，纬度在后。
		if (g.longitude > 0 && g.latitude > 0) {
			this._form['geo_location'].value = `${g.longitude},${g.latitude}`;
		}
		this._form['geo_private'].checked = !!g['private'];

		if(g.name || g.longitude || g.latitude || !!g['private']) {
			/** @type {HTMLParagraphElement} */
			const p = document.querySelector('p.geo');
			p.classList.remove('no-data');
		}
	}

	get usersForRequest() {
		const inputs = this.elemACLDialog.querySelectorAll('.list input[type=checkbox]');
		let users = [];
		inputs.forEach(i => {
			if(i.checked) {
				users.push(+i.value);
			}
		});
		return users;
	}
	set users(users) {
		this._users = users || [];

		const dialog = this.elemACLDialog;
		const list = dialog.querySelector('.list');
		list.innerHTML = '';
		this._users.forEach((u) => {
			const label = document.createElement('label');
			const input = document.createElement('input');
			input.type = 'checkbox';
			input.checked = u.can_read;
			input.value = u.user_id;
			label.appendChild(input);
			const name = document.createTextNode(u.user_name);
			label.appendChild(name);
			const li = document.createElement('li');
			li.appendChild(label)
			list.appendChild(li);
		});
	}

	get source()    {
		return this.elemSource.value;
	}

	/**
	 *
	 * @param {TimeWithZone} tvz
	 */
	_setTime(tvz)      {
		const convertToDateTimeLocalString = (date) => {
			const year = date.getFullYear();
			const month = (date.getMonth() + 1).toString().padStart(2, "0");
			const day = date.getDate().toString().padStart(2, "0");
			const hours = date.getHours().toString().padStart(2, "0");
			const minutes = date.getMinutes().toString().padStart(2, "0");
			const seconds = date.getSeconds().toString().padStart(2, "0");

			return `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`;
		};

		const d = new Date(tvz.time*1000);
		let v = `${convertToDateTimeLocalString(d)}`;
		if(tvz.zone != TimeWithZone.getTimezone()) {
			v = `${v} ${tvz.zone}`;
		}
		this._time.textContent = v;
		this._time._tvz = tvz;
	}
	/**
	 *
	 * @returns {TimeWithZone}
	 */
	_getTime() {
		return this._time._tvz;
	}

	get type() { return this.elemType.value; }
	set type(t) { this.elemType.value = t; }
	get status() { return this.elemStatus.value; }
	set status(s) { this.elemStatus.value = s; }
	get toc() { return this.elemToc.value; }
	set toc(s) { this.elemToc.value = s ? "1": "0"; }
	get top()   { return this.elemTop.value == 1; }
	set top(v)  { this.elemTop.value = v ? "1": "0"; }
	get autoIndent() { return this.elemIndent.checked; }
	set autoIndent(v) {
		this.elemIndent.checked = v;
		this.setAutoIndent(v);
	}


	set source(v)   {
		this.elemSource.value = v;
	}
	setPreview(v, ok)  {
		TaoBlog.disposeContent?.(this.elemPreviewContainer);
		if (!ok) {
			this.elemPreviewContainer.innerText = v;
			this.elemPreviewContainer.style.whiteSpace = 'pre';
		} else {
			this.elemPreviewContainer.innerHTML = v;
			this.elemPreviewContainer.style.whiteSpace = '';
			TaoBlog.initializeContent?.(this.elemPreviewContainer);
		}
	}
	setDiff(v)  {
		this.elemDiffContainer.innerHTML = v;
	}

	// debounced
	/**
	 *
	 * @param {(content: string) => void} callback
	 */
	sourceChanged(callback) {
		let debouncing;
		let compositionSource;
		const schedule = event => {
			if (this._isComposing || event?.isComposing || this._draftDialog.open) { return; }
			this._setContentChanged(true);
			clearTimeout(debouncing);
			debouncing = setTimeout(() => {
				if (!this._isComposing) { callback(this.source); }
			}, this.editor ? 1500 : 500);
		};
		this._editorContainer.addEventListener('compositionstart', () => {
			compositionSource = this.source;
			this._isComposing = true;
			clearTimeout(debouncing);
			// 忽略组词开始前尚未返回的预览，保存响应也不能清除后续输入的状态。
			this._previewRequestID++;
			this._sourceVersion++;
		}, true);
		this._editorContainer.addEventListener('compositionend', () => {
			this._isComposing = false;
			// 等编辑器同步最终确认内容后再读取 textarea。
			queueMicrotask(() => {
				if (this.source !== compositionSource || this._contentChanged) { schedule(); }
			});
		}, true);
		if (this.editor) { this.editor.addEventListener('change', schedule); }
		else { this.elemSource.addEventListener('input', schedule); }
	}

	beforeUnload(e) {
		if(this._contentChanged) {
			e.preventDefault();
			return '';
		}
	}

	async updateGeoLocations(latitude, longitude) {
		const loading = this._form.querySelector('#geo_location_loading');
		loading.classList.add('icon-loading');
		try {
			const api = `/v3/utils/geo/resolve?latitude=${latitude}&longitude=${longitude}`;
			const rsp = await fetch(api);
			if (!rsp.ok) {
				let exception = await rsp.json();
				try {
					exception = JSON.parse(exception);
					exception = exception.message ?? exception;
				}
				catch { /* empty */ }
				throw exception;
			}
			const { names } = await rsp.json();
			const datalist = this._form.querySelector('.geo datalist');
			datalist.innerHTML = '';
			(names || []).forEach(name => {
				const option = document.createElement('option');
				option.value = name;
				datalist.appendChild(option);
			});
		} finally {
			loading.classList.remove('icon-loading');
		}
	}

	setNotebookViews(editor, preview) {
		if (!editor && !preview) { return false; }
		if (this._notebookViews?.editor === editor && this._notebookViews?.preview === preview) { return true; }
		this._notebookViews = { editor, preview };
		for (const input of this._form?.querySelectorAll?.('[data-preview-render]') || []) {
			input.disabled = !editor;
			input.checked = !editor || !!this._previewRendering?.[`render_${input.dataset.previewRender}`];
		}
		this._editorContainer.parentElement?.classList.toggle('notes-split-view', editor && preview);
		this._editorContainer.style.display = editor ? '' : 'none';
		this.checkBoxTogglePreview.checked = preview;
		this.showPreview(preview);
		return true;
	}

	showPreview(show) {
		this.elemPreviewContainer.style.display = show ? 'block' : 'none';
		if (!TaoBlog.notebook) { localStorage.setItem('editor-config-show-preview', show?'1':'0'); }
		if (show) { this.updatePreview(this.source); }
	}
	setWrap(wrap) {
		const diffContainer = this.elemDiffContainer;

		if(wrap) {
			this._editorContainer.classList.remove('no-wrap');
			diffContainer.classList.remove('no-wrap');
		} else {
			this._editorContainer.classList.add('no-wrap');
			diffContainer.classList.add('no-wrap');
		}
		localStorage.setItem('editor-config-wrap', wrap?'1':'0');
	}
	showDiff() {
		showDialogWithoutAutofocus(document.querySelector('#post-diff'));
		this.updatePreview(this.source);
	}
	/**
	 * https://x.com/passluo/status/1967501847457128693
	 * @param {boolean} b
	 */
	setAutoIndent(b) {
		this.elemPreviewContainer.classList.toggle('auto-indent', b);
	}

	/**
	 *
	 * @param {File} file
	 * @param {{keepPos: Boolean, showError: boolean}} options
	 * @returns {Promise<boolean>}
	 */
	async uploadFile(file, options) {
		const f = file;

		if (f.name.trim() == '') {
			alert('无效文件名。');
			return false;
		}

		if (f.size == 0) {
			alert(`看起来不像个文件？只支持文件上传哦。\n\n${f.name}`);
			return false;
		}

		const now = this._fileManager.createFile(f, {
			path: f.name,
			size: f.size,
			type: f.type,
		}, options);

		try {
			if (f.size > (100 << 20)) {
				throw new Error(`文件太大，不予上传。`);
			}

			let fm = new FilesManager(TaoBlog.post_id);
			const meta = {};

			let rsp = await fm.create(f,
				{
					drop_gps_tags: !options.keepPos,
				},
				(p)=> {
					console.log(f.name, `${p}%`);
					now.progress = p;
				},
				meta,
			);
			// 可能会自动转换格式，所以用更新后的文件名。
			this._fileManager.updateFile(now, rsp.spec);
			now.finished = true;
			now.error('');
			return true;
		} catch(e) {
			now.error(`错误：${e.message ?? e}`, true);
			if(options.showError || !this._fileManager._dialog.open) {
				alert('错误：' + e);
			}
			return false;
		}
	}
}
