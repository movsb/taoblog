import { FilesManager } from './files.ts';

import type { FileSpec } from './files.ts';

export class FileItem extends HTMLElement {

	declare _path: HTMLElement;
	declare _progress: HTMLElement;
	declare _size: HTMLElement;
	declare _message: HTMLDivElement;
	declare _retry: HTMLDivElement;
	declare _file: File | null;
	declare _options: any;
	declare _spec: FileSpec;

	constructor() {
		super();
		this.innerHTML = `
<div>
<div class="preview">
</div>
<div class="info">
	<div class="path"></div>
	<div class="details">
		<div>
			<span class="progress"></span>
			<span class="size"></span>
		</div>
		<div class="caption">
			<a class="button">添加注释</a>
		</div>
		<div class="message"></div>
		<div class="retry"><a class="button">重试</a></div>
	</div>
</div>
</div>`;

		this._path = this.querySelector<HTMLElement>('.path')!;
		this._progress = this.querySelector<HTMLElement>('.progress')!;
		this._size = this.querySelector<HTMLElement>('.size')!;
		/** @type {HTMLDivElement} */
		this._message = (this.querySelector<HTMLElement>('.message')! as HTMLDivElement);
		/** @type {HTMLDivElement} */
		this._retry = (this.querySelector<HTMLElement>('.retry')! as HTMLDivElement);

		/** @type {File|null} */
		this._file = null;
	}

	_formatFileSize(bytes: any) {
		if (bytes === 0) return '0 B';
		const units = ['B', 'KB', 'MB', 'GB', 'TB'];
		const k = 1024;
		const i = Math.floor(Math.log(bytes) / Math.log(k));
		const size = bytes / Math.pow(k, i);
		return size.toFixed(2).replace(/\.00$/, '') + ' ' + units[i];
	}

	// 修改以下属性时注意同步到拖动排序拷贝元素。

	get options() { return this._options; }
	set options(value: any) { this._options = value; }
	get file() { return this._file; }
	set file(value: File | null) { this._file = value; }

	get spec() { return this._spec; }

	/**
	 *
	 * @param {{}} spec
	 * @param {boolean} preview
	 */
	setSpec(spec: any, preview: boolean) {
		if (!spec) { throw new Error('错误的文件元信息。'); }

		/** @type {FileSpec} */
		this._spec = spec;
		this._path.innerText = this._spec.path;
		this._path.title = this._spec.path;
		this._size.innerText = `大小：${this._formatFileSize(this._spec.size)}`;

		const fullPath = `/${TaoBlog.post_id}/${encodeURIComponent(this._spec.path)}`;

		const previewContainer = this.querySelector<HTMLElement>('.preview')!;
		previewContainer.innerHTML = '';
		let elem: any = null;

		const type = spec.type ?? '';
		const isImage = /^image\//.test(type);
		const isVideo = /^video\//.test(type);

		if(isImage) {
			const img = document.createElement('img');
			if(preview) img.src = fullPath;
			elem = img;
		} else if(isVideo) {
			const video = document.createElement('video');
			if(preview) video.src = fullPath;
			elem = video;
		} else {
			const img = document.createElement('img');
			if(preview) img.src = 'file.png';
			elem = img;
		}

		elem.title = `文件名：${this._spec.path}`;

		previewContainer.appendChild(elem);
	}

	set finished(b: boolean) {
		this._progress.innerText = '';
		this.classList.toggle('finished', b);
	}
	get finished() {
		return this.classList.contains('finished');
	}

	set progress(v: any) {
		const s = v == 100 ? '处理中...' : `上传中：${v}%`;
		this._progress.innerText = s;
	}

	/**
	 *
	 * @param {string} message
	 * @param {boolean} showRetry
	 */
	error(message: string, showRetry?: boolean) {
		if (message) {
			this._message.innerText = message;
			this._message.classList.add('error');
			this._message.style.display = 'block';
			this._progress.innerText = '';
			if (this._file && showRetry) {
				this._retry.style.display = 'block';
			}
		} else {
			this._message.style.display = 'none';
			this._retry.style.display = 'none';
		}
	}

	getInsertionText() {
		const _encodePathAsURL = (s: any) => {
			// https://en.wikipedia.org/wiki/Percent-encoding
			// 只是尽量简单地编码必要的字符，不然会在 Markdown 里面很难看。
			// ! # $ & ' ( ) * + , / : ; = ? @ [ ]
			// 外加 % 空格
			const re = /!|#|\$|&|'|\(|\)|\*|\+|,|\/|:|;|=|\?|@|\[|\]|%| /g;
			return s.replace(re, (c: any) => '%' + c.codePointAt(0).toString(16).toUpperCase());
		}

		const f = this._spec;
		const pathEncoded = _encodePathAsURL(f.path);

		// 通通插入成图片，后端根据 type 自动修改插入类型。
		return `![](${pathEncoded})\n`;
	}
}

class MyFileList extends HTMLElement {

	declare _list: HTMLOListElement;
	declare _sortable: any;
	declare _onSelectionChange: (selected: FileItem[]) => void;
	declare _onEditCaption: any;
	declare _onRetry: (fi: FileItem) => void;
	declare _onUserSorted: any;

	connectedCallback() {
		this.innerHTML = `<ol></ol>`
		this._list = (this.querySelector<HTMLElement>('ol')! as HTMLOListElement);

		this.addEventListener('click', (e: PointerEvent) => {
			const target = (e.target as HTMLElement);
			if(target.tagName == 'A' && target.parentElement?.classList.contains('caption')) {
				const fi = target.closest<HTMLElement>('file-list-item')!;
				this._onEditCaption && this._onEditCaption(fi);
				return;
			}
			if(target.tagName == 'A' && target.parentElement?.classList.contains('retry')) {
				/** @type {FileItem} */
				const fi = target.closest<HTMLElement>('file-list-item')! as FileItem;
				this._onRetry && this._onRetry(fi);
				return;
			}

			const li = target.closest<HTMLElement>('li')!;
			if (!li) { return; }
			li.classList.toggle('selected');

			console.log('选中的文件：', this.getSelectedItems());
			if (this._onSelectionChange) {
				this._onSelectionChange(this.getSelectedItems());
			}
		});

		this._sortable = new Sortable(
			this._list,
			{
				handle: '.preview',
				animation: 150,
				onClone: function(event: any) {
					const old = event.item.firstElementChild;
					/** @type {FileItem} */
					const cloned = event.clone.firstElementChild as FileItem;
					cloned.setSpec(old.spec, true);
					cloned.options = old.options;
					cloned.file = old.file;
					console.log('拷贝元素', event);
				},
				onEnd: () => {
					this._onUserSorted?.();
				},
			},
		)
	}

	/**
	 * @returns {FileItem[]}
	 */
	getSelectedItems() {
		return Array.from(this.querySelectorAll<FileItem>('li.selected file-list-item'));
	}

	/**
	 *
	 * @param {(a: FileItem, b: FileItem) => number} cmp
	 */
	sort(cmp: (a: FileItem, b: FileItem) => number) {
		/** @type {HTMLLIElement[]} */
		const items = Array.from(this._list.children) as HTMLLIElement[];
		const sorted = items.sort((a: HTMLLIElement,b: HTMLLIElement)=>{
			/** @type {FileItem} */
			const fi1 = a.querySelector<FileItem>('file-list-item')! as FileItem;
			/** @type {FileItem} */
			const fi2 = b.querySelector<FileItem>('file-list-item')! as FileItem;
			return cmp(fi1, fi2);
		}).map((li: HTMLLIElement) => li.dataset.id);
		this._sortable.sort(sorted);
	}

	/**
	 * 选中指定文件路径的文件。
	 * @param {string} path
	 * @returns {boolean}
	 */
	select(path: string) {
		// 取消任何选择。
		Array.from(this.items).forEach((fi: FileItem) => {
			const li = fi.closest<HTMLElement>('li')!;
			li.classList.remove('selected');
		});

		const anchor = Array.from(this.items).find((fi: FileItem) => fi.spec.path == path);
		if(anchor) {
			anchor.scrollIntoView();

			const li = anchor.closest<HTMLElement>('li')!;
			li.classList.add('selected');

			console.log('选中的文件：', this.getSelectedItems());
			if (this._onSelectionChange) {
				this._onSelectionChange(this.getSelectedItems());
			}
		}
	}

	/**
	 * 选中所有文件（不包含隐藏的）。
	 */
	selectAll() {
		const items = this.querySelectorAll<HTMLElement>('li:not(.hidden)');
		items.forEach((item: HTMLElement) => item.classList.add('selected'));
		console.log('选中的文件：', this.getSelectedItems());
		if (this._onSelectionChange) {
			this._onSelectionChange(this.getSelectedItems());
		}
	}

	clearSelection() {
		this.querySelectorAll<HTMLElement>('li.selected').forEach((li: HTMLElement) => {
			li.classList.remove('selected');
		});
		this._onSelectionChange && this._onSelectionChange([]);
	}

	/**
	 * 注册选中文件变化时的回调函数。
	 * @param {(selected: FileItem[]) => void} callback - 当文件选择状态发生变化时调用，参数为当前被选中的 FileItem 节点列表。
	 */
	onSelectionChange(callback: (selected: FileItem[]) => void) {
		this._onSelectionChange = callback;
	}
	onEditCaption(callback: any) {
		this._onEditCaption = callback;
	}
	/**
	 * @param {(fi: FileItem) => void} callback
	 */
	onRetry(callback: (fi: FileItem) => void) {
		this._onRetry = callback;
	}
	onUserSorted(callback: any) {
		this._onUserSorted = callback;
	}

	/**
	 *
	 * @param {*} spec
	 * @param {File} file
	 * @param {{keepPos: Boolean}} options
	 * @returns {FileItem}
	 */
	addNew(file: File, spec: any, options: { keepPos: boolean; }) {
		/** @type {FileItem[]} */
		const items = this._list.querySelectorAll<FileItem>('file-list-item') as unknown as FileItem[];
		const existed = Array.from(items).filter((fi: FileItem) => fi.spec.path == spec.path);
		if (existed?.length > 0) { return existed[0]; }
		return this._insert(file, spec, options, false);
	}

	removeFile(fi: any) {
		const li = fi.closest('li')!;
		li.remove();
	}

	/**
	 *
	 * @param {HTMLUListElement|HTMLOListElement} list
	 * @param {File | null} file
	 * @param {*} spec
	 * @param {boolean} preview
	 * @returns
	 */
	_insert(file: File | null, spec: any, options: any, preview: boolean) {
		const li = document.createElement('li');
		li.dataset.id = spec.path;
		const fi = new FileItem();
		li.appendChild(fi);
		this._list.appendChild(li);
		fi.setSpec(spec, preview);
		fi.file = file;
		fi.options = options;
		return fi;
	}

	// 如果同一张图片上传了两遍，则可能由前一张图片被转换了格式，导致出现两条记录。
	// 所以不能直接改 spec，需要去重。
	/**
	 *
	 * @param {FileItem} fi
	 * @param {*} spec
	 */
	updateSpec(fi: FileItem, spec: any) {
		const fis = this.querySelectorAll<FileItem>('file-list-item');
		fis.forEach((f: FileItem) => {
			if (f._spec.path == spec.path && f != fi) {
				this.removeFile(f);
			}
		});
		fi.setSpec(spec, true);
		fi.closest<HTMLElement>('li')!.dataset.id = spec.path;
	}

	set files(list: any) {
		this._list.innerHTML = '';
		list.forEach((f: any) => {
			const fi = this._insert(null, f, {}, true);
			fi.finished = true;
		});
	}

	/**
	 * @returns {FileItem[]}
	 */
	get items() {
		return Array.from(this._list.querySelectorAll<FileItem>('file-list-item'));
	}

	/**
	 *
	 * @param {(fi: FileItem) => boolean} predicate
	 */
	filterItems(predicate: (fi: FileItem) => boolean) {
		this.items.forEach((fi: FileItem) => {
			const show = predicate(fi);
			const li = fi.closest<HTMLElement>('li')!;
			li.classList.toggle('hidden', !show);
		});
	}
}

customElements.define('file-list', MyFileList);
customElements.define('file-list-item', FileItem);

class FileCreationDialog {
	declare _options: {
		onSave: (type: string, path: string, data: string) => Promise<boolean | void>;
	};
	declare _dialog: HTMLDialogElement;
	declare _form: HTMLFormElement;
	declare _type: HTMLSelectElement;
	declare _name: HTMLInputElement;

	/**
	 * @typedef {Object} FileCreationDialogOptions
	 * @property {(type: string, path: string, data: string) => Promise<boolean | void>} onSave
	 *
	 * @param {FileCreationDialogOptions} options
	 */
	constructor(options: { onSave: (type: string, path: string, data: string) => Promise<boolean | void> }) {
		this._options = options;

		/** @type {HTMLDialogElement} */
		this._dialog = document.querySelector<HTMLDialogElement>('dialog[name=create-file-dialog]')!;
		/** @type {HTMLFormElement} */
		this._form = this._dialog.querySelector<HTMLFormElement>('form')!;
		/** @type {HTMLSelectElement} */
		this._type = this._dialog.querySelector<HTMLSelectElement>('select[name=type]')!;
		/** @type {HTMLInputElement} */
		this._name = this._dialog.querySelector<HTMLInputElement>('input[name=name]')!;

		this._form.addEventListener('submit', async (e: SubmitEvent)=>{
			e.preventDefault();

			let path = this._name.value;
			let type = 'text/plain';
			let data = '';

			if(path.trim() == '') {
				alert('文件名不能为空。');
				return;
			}

			switch (this._type.value) {
			default:
				alert('未知文件类型。');
				return
			case 'text':
				type = 'text/plain';
				break;
			case 'table':
				path += '.table';
				data = '<table><tbody><tr><td>&nbsp;</td><td>&nbsp;</td></tr><tr><td>&nbsp;</td><td>&nbsp;</td></tr></tbody></table>';
				break;
			case 'drawio':
				path += '.drawio';
				data = '<mxGraphModel dx="1380" dy="912" grid="1" gridSize="10" guides="1" tooltips="1" connect="1" arrows="1" fold="1" page="1" pageScale="1" pageWidth="1169" pageHeight="827" math="0" shadow="0"><root><mxCell id="0" /><mxCell id="1" parent="0" /></root></mxGraphModel>';
				break;
			case 'tldraw':
				path += '.tldraw';
				data = '{}';
				break;
			}

			if(await this._options.onSave(type, path, data)) {
				this.close();
			}
		});
	}

	close() {
		this._dialog.close();
	}

	showModal() {
		this._type.value = 'table';
		this._name.value = '';
		this._dialog.showModal();
	}
}

export class FileManagerDialog {
	declare _options: {
		onInsert: (selected: FileItem[]) => void;
		onRetryUploadFile: (fi: FileItem) => void;
		onDelete: (selected: FileItem[]) => void;
		onChooseFiles: () => void;
		onCreateFile: (type: string, path: string, data: string) => Promise<boolean | void>;
		onEditFile: (path: string) => void;
		onRefreshList: () => void;
		onShowUnused: (b: boolean) => void;
	};
	declare _dialog: HTMLDialogElement;
	declare _fileList: MyFileList;
	declare _fileCreationDialog: FileCreationDialog;

	/**
	 *
	 * @param {{
	 *      onInsert: (selected: FileItem[]) => void,
	 *      onRetryUploadFile: (fi: FileItem) => void,
	 *      onDelete: (selected: FileItem[]) => void,
	 *      onChooseFiles: () => void,
	 *      onCreateFile: (type: string, path: string, data: string) => Promise<boolean | void>,
	 *      onEditFile: (path: string) => void,
	 *      onRefreshList: () => void,
	 *      onShowUnused: (b: boolean) => void,
	 * }} options
	 */
	constructor(options: { onInsert: (selected: FileItem[]) => void; onRetryUploadFile: (fi: FileItem) => void; onDelete: (selected: FileItem[]) => void; onChooseFiles: () => void; onCreateFile: (type: string, path: string, data: string) => Promise<boolean | void>; onEditFile: (path: string) => void; onRefreshList: () => void; onShowUnused: (b: boolean) => void; }) {
		this._options = options;
		/** @type {HTMLDialogElement} */
		this._dialog = document.querySelector<HTMLDialogElement>('dialog[name="file-manager"]')!;
		/** @type {MyFileList} */
		this._fileList = this._dialog.querySelector<MyFileList>('file-list')!;

		this._fileCreationDialog = new FileCreationDialog({
			onSave: async (type: string, path: string, data: string) => {
				const success =  await this._options.onCreateFile(type, path, data);
				if(success) {
					this._fileCreationDialog.close();
					this._fileList.select(path);
					this.close();
				}
			},
		});

		this._dialog.querySelector<HTMLElement>('.insert')!.addEventListener('click', (e: Event) => {
			e.stopPropagation();
			e.preventDefault();
			const selected = this._fileList.getSelectedItems();
			if (selected.length <= 0) { return; }
			if(Array.from(selected).some((fi: FileItem) => !fi.finished)) {
				alert('选中了未完成处理的文件。');
				return;
			}
			this._options?.onInsert?.(selected);
		});
		this._dialog.querySelector<HTMLElement>('.select-none')!.addEventListener('click', (e: Event)=>{
			e.preventDefault();
			e.stopPropagation();
			this.clearSelection();
		});
		this._dialog.querySelector<HTMLElement>('.select-all')!.addEventListener('click', (e: Event)=>{
			e.preventDefault();
			e.stopPropagation();
			this._fileList.selectAll();
		});
		this._dialog.querySelector<HTMLButtonElement>('button.tiled')!.addEventListener('click', (e: Event)=>{
			e.preventDefault();
			e.stopPropagation();
			this.switchView();
		});
		this._dialog.querySelector<HTMLButtonElement>('button.refresh')!.addEventListener('click', (e: Event) => {
			e.preventDefault();
			e.stopPropagation();
			this._options.onRefreshList?.();
		});
		this._dialog.querySelector<HTMLButtonElement>('button.filtered')!.addEventListener('click', (e: Event) => {
			e.preventDefault();
			e.stopPropagation();
			this._toggleShowUnused((e.target as HTMLButtonElement));
		});
		this._dialog.querySelector<HTMLElement>('.delete')!.addEventListener('click', ()=>{
			const selected = this._fileList.getSelectedItems();
			this._options?.onDelete?.(selected);
		});
		this._dialog.querySelector<HTMLElement>('.upload')!.addEventListener('click', ()=>{
			this._options?.onChooseFiles?.();
		});
		this._dialog.querySelector<HTMLButtonElement>('button.create')!.addEventListener('click', () => {
			this._fileCreationDialog.showModal();
		});
		this._dialog.querySelector<HTMLButtonElement>('button.edit')!.addEventListener('click', ()=>{
			this._options.onEditFile(this._fileList.getSelectedItems()[0].spec.path);
		});

		this._fileList.onSelectionChange((selected: FileItem[]) => {
			const btnInsert = this._dialog.querySelector<HTMLButtonElement>('.insert')!;
			const btnDelete = this._dialog.querySelector<HTMLButtonElement>('.delete')!;
			const btnSelectNone = this._dialog.querySelector<HTMLButtonElement>('.select-none')!;
			/** @type {HTMLButtonElement} */
			const btnEdit = this._dialog.querySelector<HTMLElement>('.edit')! as HTMLButtonElement;

			btnInsert.disabled = selected.length <= 0;
			btnDelete.disabled = selected.length <= 0;
			btnSelectNone.disabled = selected.length <= 0;

			let canEdit = false;
			if (selected.length == 1) {
				const fi = selected[0];
				if(fi.spec.path.endsWith('.table')) {
					canEdit = true;
				}
				if(fi.spec.path.endsWith('.drawio')) {
					canEdit = true;
				}
				if(fi.spec.path.endsWith('.tldraw')) {
					canEdit = true;
				}
			}
			btnEdit.disabled = !canEdit;
		});

		this._fileList.onEditCaption(async (fi: any) => {
			/** @type {HTMLDialogElement} */
			const dialog = this._dialog.querySelector<HTMLDialogElement>('dialog[name="file-source-dialog"]')! as HTMLDialogElement;
			const captionEditor = dialog.querySelector<HTMLTextAreaElement>('textarea')!;
			dialog.querySelector<HTMLElement>('.save')!.onclick = async ()=> {
				console.log('点击保存');
				const loading = dialog.querySelector<HTMLElement>('.status-icon')!;
				try {
					loading.classList.add('loading');
					const caption = captionEditor.value;
					await new FilesManager(TaoBlog.post_id).updateCaption(fi.spec.path, caption);
					fi.spec.meta.source.caption = caption;
					dialog.close();
				} catch(e: any) {
					alert(e);
				} finally {
					loading.classList.remove('loading');
				}
			};
			if(!fi.spec.meta.source) { fi.spec.meta.source = {}; }
			captionEditor.value = fi.spec.meta.source.caption ?? '';
			dialog.showModal();
		});
		this._fileList.onRetry(this._options.onRetryUploadFile);
		this._fileList.onUserSorted(()=>{
			/** @type {HTMLSelectElement} */
			const select = this._dialog.querySelector<HTMLSelectElement>('select.sort')! as HTMLSelectElement;
			select.selectedIndex = 0;
		});

		this._dialog.querySelector<HTMLSelectElement>('select.sort')!.addEventListener('change', (e: Event) => {
			this._sortFiles();
		});
	}
	close() {
		this._dialog.close();
	}
	show() {
		this._dialog.inert = true;
		this._dialog.show();
		this._dialog.inert = false;
		// 全屏编辑的时候被盖住了。
		// 全局设置好像问题不大？
		this._dialog.style.zIndex = '999';
	}
	showModal() {
		this._dialog.showModal();
	}
	clearSelection() {
		this._fileList.clearSelection();
	}
	switchView() {
		const name = 'view-tiled';
		this._fileList.classList.toggle(name);
	}
	/**
	 *
	 * @param {HTMLButtonElement} btn
	 */
	_toggleShowUnused(btn: HTMLButtonElement) {
		const unused = btn.dataset.unused == '1';
		this._options.onShowUnused(!unused);
		btn.dataset.unused = unused ? '0' : '1';
		btn.textContent = !unused ? '显示全部' : '显示未用';
	}

	updateUsedFilesList() {
		const btn = this._dialog.querySelector<HTMLButtonElement>('button.filtered')!;
		const unused = btn.dataset.unused == '1';
		this._options.onShowUnused(unused);
	}

	/**
	 *
	 * @param {(fi: FileItem) => boolean} predicate
	 */
	filterItems(predicate: (fi: FileItem) => boolean) {
		this._fileList.filterItems(predicate);
	}

	set files(list: any) {
		console.log(list);
		this._fileList.files = list;
		this.updateUsedFilesList();
		this._sortFiles();
	}

	showUploadFile() {
		this._options?.onChooseFiles?.();
	}

	/**
	 *
	 * @param {FileItem} fi
	 */
	removeFile(fi: FileItem) {
		return this._fileList.removeFile(fi);
	}

	removeFileByPath(path: any) {
		const items = Array.from(this._fileList.items);
		const item = items.find((fi: FileItem) => fi.spec.path == path);
		if(item) return this.removeFile(item);
		return false;
	}

	/**
	 *
	 * @param {File} file
	 * @param {{
	 *      path: string,
	 *      size: number,
	 *      type: string,
	 * }} spec
	 */
	createFile(file: File, spec: { path: string; size: number; type: string; }, options: any) {
		const ret = this._fileList.addNew(file, spec, options);
		this._sortFiles();
		return ret;
	}

	updateFile(fi: any, spec: any) {
		const ret = this._fileList.updateSpec(fi, spec);
		this._sortFiles();
		return ret;
	}

	_sortFiles() {
		const rule = this._dialog.querySelector<HTMLSelectElement>('select.sort')!.value;
		/** @type {(a: FileItem, b: FileItem) => number} */
		let cmp: ((a: FileItem, b: FileItem) => number) | null = null;
		switch(rule) {
		case 'name_asc':
			cmp = (a: FileItem, b: FileItem) => a.spec.path.localeCompare(b.spec.path);
			break;
		case 'name_desc':
			cmp = (a: FileItem, b: FileItem) => -(a.spec.path.localeCompare(b.spec.path));
			break;
		case 'time_asc':
			cmp = (a: FileItem, b: FileItem) => a.spec.time - b.spec.time;
			break;
		case 'time_desc':
			cmp = (a: FileItem, b: FileItem) => -(a.spec.time - b.spec.time);
			break;
		}
		if(!cmp) { return; }
		if (cmp) this._fileList.sort(cmp);
	}
}
