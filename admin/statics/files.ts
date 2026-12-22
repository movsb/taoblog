const message = (document.getElementById('message') as HTMLElement);
const textDialog = (document.getElementById('text-dialog') as HTMLElement);
const uploadDialog = (document.getElementById('upload-dialog') as HTMLElement);
const textForm = (document.getElementById('text-form') as HTMLElement);
const uploadForm = (document.getElementById('upload-form') as HTMLElement);
const endpoint = (path: any) => `files/data?path=${encodeURIComponent(path)}`;
const publicPath = (path: any) => '/' + path.split('/').map(encodeURIComponent).join('/');
const maxSize = 1 << 20;
let editingPath: any = null;
let originalText = '';
let useCRLF = false;
let busy = false;

async function request(path: any, options: any = {}) {
	const response = await fetch(endpoint(path), {
		...options,
		headers: { 'X-Requested-With': 'TaoBlog' },
	});
	if (!response.ok) throw new Error(await response.text());
	return response;
}

function decodeText(data: any) {
	try {
		const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(data);
		if (/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/u.test(text)) throw new Error('binary');
		return text;
	} catch {
		throw new Error('此文件不是 UTF-8 纯文本，无法在线编辑。请打开后另存，在本地修改并重新上传。');
	}
}

async function editFile(file: any) {
	const data = await (await request(file.path)).arrayBuffer();
	const text = decodeText(data);
	(textForm as HTMLFormElement).reset();
	editingPath = file.path;
	useCRLF = text.includes('\r\n') && !/(?<!\r)\n/u.test(text);
	((textForm as HTMLFormElement).elements as NamedFormElements).path.value = '/' + file.path;
	((textForm as HTMLFormElement).elements as NamedFormElements).path.readOnly = true;
	((textForm as HTMLFormElement).elements as NamedFormElements).content.value = text;
	originalText = ((textForm as HTMLFormElement).elements as NamedFormElements).content.value;
	(document.getElementById('text-title') as HTMLElement).textContent = '编辑文件';
	textForm.querySelector<HTMLElement>('[type=submit]')!.textContent = '保存';
	textForm.querySelector<HTMLElement>('[role=status]')!.textContent = '';
	(textDialog as HTMLDialogElement).showModal();
	((textForm as HTMLFormElement).elements as NamedFormElements).content.focus();
}

async function refresh() {
	const files = await (await request('')).json() || [];
	const list = (document.getElementById('files') as HTMLElement);
	list.replaceChildren();
	(document.getElementById('empty') as HTMLElement).hidden = files.length > 0;
	for (const file of files) {
		const item = document.createElement('li');
		const path = document.createElement('div');
		path.className = 'file-path';
		path.textContent = '/' + file.path;
		const actions = document.createElement('div');
		actions.className = 'file-item-actions';
		item.append(path, actions);
		list.append(item);
		for (const [label, action] of [
			['打开', () => { window.open(publicPath(file.path), '_blank', 'noopener,noreferrer'); }],
			['编辑', () => editFile(file)],
			['删除', async () => {
				if (!confirm(`删除 /${file.path}？`)) return;
				await request(file.path, { method: 'DELETE' });
				message.textContent = '已删除 /' + file.path;
				await refresh();
			}],
		] as Array<[string, () => void | Promise<void>]>) {
			const button = document.createElement('button');
			button.type = 'button';
			button.textContent = label;
			button.setAttribute('aria-label', `${label} /${file.path}`);
			button.onclick = async () => {
				button.disabled = true;
				message.textContent = '';
				try { await action(); }
				catch (error: any) { message.textContent = error.message; }
				finally { button.disabled = false; }
			};
			actions.append(button);
		}
	}
}

function destination(input: any) {
	const path = input.value;
	const name = path.slice(1);
	if (!path.startsWith('/') || !name || name.split('/').some((part: any) => !part || part === '.' || part === '..') || /[{}\\\x00-\x1f\x7f]/u.test(name)) {
		throw new Error('请输入以 / 开头的文件路径，例如 /robots.txt；路径不能包含空目录、. 或 ..。');
	}
	return name;
}

function setBusy(form: any, value: any) {
	busy = value;
	for (const button of form.querySelectorAll('button')) button.disabled = value;
	for (const input of form.querySelectorAll('input, textarea')) input.disabled = value;
}

async function save(form: any, dialog: any, path: any, body: any) {
	const status = form.querySelector('[role=status]')!;
	if (new Blob([body]).size > maxSize) throw new Error('文件太大，最大支持 1 MiB。');
	setBusy(form, true);
	status.textContent = '正在保存…';
	try {
		await request(path, { method: 'PUT', body });
		dialog.close();
		message.textContent = '已保存 /' + path;
		try { await refresh(); }
		catch (error: any) { message.textContent += '；刷新列表失败：' + error.message; }
	} finally {
		setBusy(form, false);
	}
}

(document.getElementById('new-text') as HTMLElement).onclick = () => {
	(textForm as HTMLFormElement).reset();
	editingPath = null;
	originalText = '';
	useCRLF = false;
	((textForm as HTMLFormElement).elements as NamedFormElements).path.readOnly = false;
	(document.getElementById('text-title') as HTMLElement).textContent = '新建文本文件';
	textForm.querySelector<HTMLElement>('[type=submit]')!.textContent = '创建文件';
	textForm.querySelector<HTMLElement>('[role=status]')!.textContent = '';
	(textDialog as HTMLDialogElement).showModal();
};
(document.getElementById('new-upload') as HTMLElement).onclick = () => {
	(uploadForm as HTMLFormElement).reset();
	uploadForm.querySelector<HTMLElement>('[role=status]')!.textContent = '';
	(uploadDialog as HTMLDialogElement).showModal();
};
((uploadForm as HTMLFormElement).elements as NamedFormElements).file.onchange = () => {
	const file = (((uploadForm as HTMLFormElement).elements as NamedFormElements).file.files)![0];
	if (file && !((uploadForm as HTMLFormElement).elements as NamedFormElements).path.value) ((uploadForm as HTMLFormElement).elements as NamedFormElements).path.value = '/' + file.name;
};

textForm.onsubmit = async (event: any) => {
	event.preventDefault();
	if (busy) return;
	const status = textForm.querySelector<HTMLElement>('[role=status]')!;
	status.textContent = '';
	try {
		const path = destination(((textForm as HTMLFormElement).elements as NamedFormElements).path);
		const text = ((textForm as HTMLFormElement).elements as NamedFormElements).content.value;
		setBusy(textForm, true);
		if (editingPath === null) {
			const files = await (await request('')).json() || [];
			if (files.some((file: any) => file.path === path)) throw new Error('此路径已有文件，请从列表中选择“编辑”，或使用其他路径。');
		}
		await save(textForm, textDialog, path, useCRLF ? text.replace(/\n/g, '\r\n') : text);
	} catch (error: any) { status.textContent = error.message; }
	finally { setBusy(textForm, false); }
};
uploadForm.onsubmit = async (event: any) => {
	event.preventDefault();
	if (busy) return;
	const status = uploadForm.querySelector<HTMLElement>('[role=status]')!;
	status.textContent = '';
	try {
		const path = destination(((uploadForm as HTMLFormElement).elements as NamedFormElements).path);
		const file = (((uploadForm as HTMLFormElement).elements as NamedFormElements).file.files)![0];
		if (!file) throw new Error('请先选择文件。');
		if (file.size > maxSize) throw new Error('文件太大，最大支持 1 MiB。');
		setBusy(uploadForm, true);
		const files = await (await request('')).json() || [];
		if (files.some((file: any) => file.path === path) && !confirm(`/${path} 已存在，是否替换？`)) return;
		await save(uploadForm, uploadDialog, path, file);
	} catch (error: any) { status.textContent = error.message; }
	finally { setBusy(uploadForm, false); }
};

for (const dialog of [textDialog, uploadDialog]) {
	const cancel = (event: any) => {
		event.preventDefault();
		if (busy) return;
		if (dialog === textDialog && ((textForm as HTMLFormElement).elements as NamedFormElements).content.value !== originalText && !confirm('放弃未保存的文本修改？')) return;
		(dialog as HTMLDialogElement).close();
	};
	dialog.addEventListener('cancel', cancel);
	dialog.querySelector<HTMLElement>('.cancel')!.onclick = cancel;
}
refresh().catch((error: any) => { message.textContent = error.message; });
