/**
 * @import { readFileAsDataURL } from '../dynamic/utils.ts';
 */

const userID = TaoBlog.getUserID();

async function register() {
	try {
		let wa = new WebAuthn();
		await wa.register();
		const count = (document.getElementById('passkey-count') as HTMLElement);
		count.textContent = String(Number(count.textContent) + 1);
		alert('新的通行密钥注册成功。');
	} catch(e: any) {
		if (e instanceof DOMException && ["NotAllowedError", "AbortError"].includes(e.name)) {
			console.log('已取消操作。');
			return;
		}
		alert(e);
	}
}
async function switchUser() {
	try {
		let wa = new WebAuthn();
		await wa.login();
		location.reload();
	} catch(e: any) {
		if (e instanceof DOMException && ["NotAllowedError", "AbortError"].includes(e.name)) {
			console.log('已取消操作。');
			return;
		}
		alert(e);
	}
}

const accountDialog = (document.getElementById('account-dialog') as HTMLElement);
const accountForms = ['nickname', 'email'].map((field: string) => (document.getElementById(`${field}-form`) as HTMLElement));
let pendingAccountSaves = 0;

function setAccountEditing(form: any, editing: any) {
	form.querySelector('input')!.hidden = !editing;
	form.querySelector('.field-value')!.hidden = editing;
	form.querySelector('.action-label')!.textContent = editing ? '保存' : '编辑';
}

(document.getElementById('open-account-settings') as HTMLElement).addEventListener('click', () => {
	for (const form of accountForms) {
		(form as HTMLFormElement).reset();
		setAccountEditing(form, false);
		form.querySelector<HTMLElement>('[role=status]')!.textContent = '';
	}
	(document.getElementById('profile-status') as HTMLElement).textContent = '';
	accountDialog.inert = true;
	try {
		(accountDialog as HTMLDialogElement).showModal();
	} finally {
		accountDialog.inert = false;
	}
});
(document.getElementById('close-account-settings') as HTMLElement).addEventListener('click', () => (accountDialog as HTMLDialogElement).close());
accountDialog.addEventListener('cancel', (event: Event) => {
	if (pendingAccountSaves) { event.preventDefault(); }
});

for (const field of ['nickname', 'email']) {
	const form = (document.getElementById(`${field}-form`) as HTMLElement);
	const input = ((form as HTMLFormElement).elements as NamedFormElements)[field];
	const button = form.querySelector<HTMLButtonElement>('.edit-account-field')!;
	const status = form.querySelector<HTMLElement>('[role=status]')!;
	button.addEventListener('click', () => {
		if (input.hidden) {
			status.textContent = '';
			setAccountEditing(form, true);
			input.focus();
		} else {
			(form as HTMLFormElement).requestSubmit();
		}
	});
	form.addEventListener('submit', async (event: SubmitEvent) => {
		event.preventDefault();
		if (button.disabled || input.hidden || !(form as HTMLFormElement).reportValidity()) { return; }
		const value = input.value;
		if (value === input.defaultValue) {
			status.textContent = '';
			setAccountEditing(form, false);
			return;
		}
		pendingAccountSaves++;
		button.disabled = input.disabled = true;
		(document.getElementById('close-account-settings') as HTMLButtonElement).disabled = true;
		status.textContent = '保存中…';
		try {
			const response = await fetch(`/v3/users/${userID}`, {
				method: 'PATCH',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ user: { [field]: value }, [`update_${field}`]: true }),
			});
			if (!response.ok) { throw new Error('保存失败，请重试。'); }
			input.defaultValue = value;
			form.querySelector<HTMLElement>('.field-value')!.textContent = value || '未设置';
			setAccountEditing(form, false);
			if (field === 'nickname') { (document.getElementById('profile-name') as HTMLElement).textContent = value; }
			status.textContent = '已保存。';
		} catch (error: any) {
			status.textContent = error.message || '保存失败，请重试。';
		} finally {
			pendingAccountSaves--;
			button.disabled = input.disabled = false;
			(document.getElementById('close-account-settings') as HTMLButtonElement).disabled = pendingAccountSaves > 0;
		}
	});
}

/** @type {HTMLImageElement} */
const avatarImg = document.getElementById('avatar') as HTMLImageElement;
document.querySelector<HTMLElement>('.avatar-button')!.addEventListener('click', () => {
	/** @type {HTMLInputElement} */
	const file = document.getElementById('avatar-file') as HTMLInputElement;
	file.onchange = async () => {
		console.log(file.files);
		if((file.files)!.length != 1) {
			return;
		}

		const f0 = (file.files)![0];
		if(f0.size <= 0 || f0.size > 10<<20) {
			alert('文件太小或太大。');
			return;
		}
		/** @type {HTMLParagraphElement} */
		const status = document.querySelector<HTMLElement>('#avatar-wrapper .uploading')! as HTMLParagraphElement;
		status.style.display = 'block';

		try {
			const url = await readFileAsDataURL(f0);
			console.log(url);

			const rsp = await fetch(`/v3/users/${userID}`, {
				method: `PATCH`,
				body: JSON.stringify({
					user: {
						avatar: url,
					},
					update_avatar: true,
				}),
			});
			if(!rsp.ok) {
				throw await rsp.text();
			}
			const u = new URL(avatarImg.src);
			const s = new URLSearchParams(u.search);
			s.set('_', String(new Date().getTime()));
			u.search = '?' + s.toString();
			avatarImg.src = u.toString();
		} catch (e: any) {
			alert('更新失败：' + e);
		} finally {
			status.style.display = 'none';
		}
	};
	file.click();
});
for (const name of ['calendar', 'caldav']) {
	const dialog = (document.getElementById(`${name}-dialog`) as HTMLElement);
	if (!dialog) continue;
	(document.getElementById(`open-${name}-guide`) as HTMLElement).addEventListener('click', () => {
		dialog.querySelector<HTMLElement>('[data-copy-status]')!.textContent = '';
		dialog.inert = true;
		try {
			(dialog as HTMLDialogElement).showModal();
		} finally {
			dialog.inert = false;
		}
	});
	(document.getElementById(`close-${name}-guide`) as HTMLElement).addEventListener('click', () => (dialog as HTMLDialogElement).close());
}

for (const button of document.querySelectorAll<HTMLElement>('[data-guide-copy]')) {
	button.addEventListener('click', async () => {
		const input = (document.getElementById((button.dataset.guideCopy)!) as HTMLElement);
		const status = button.closest<HTMLDialogElement>('dialog')!.querySelector<HTMLElement>('[data-copy-status]')!;
		try {
			await navigator.clipboard.writeText((input as HTMLInputElement).value);
			status.textContent = (button.getAttribute('aria-label'))!.replace('复制', '') + '已复制。';
		} catch {
			input.focus();
			(input as HTMLInputElement).select();
			status.textContent = '请复制已选中的内容。';
		}
	});
}

const themeSwitch = (document.getElementById('theme-switch') as HTMLElement);
const themeMenu = (document.getElementById('theme-menu') as HTMLElement);
if (themeSwitch && themeMenu) {
	const options = [...themeMenu.querySelectorAll<HTMLButtonElement>('button')];
	const position = () => {
		const rect = themeSwitch.getBoundingClientRect();
		themeMenu.style.right = Math.max(8, innerWidth - rect.right) + 'px';
		themeMenu.style.top = rect.bottom + 6 + 'px';
	};
	themeMenu.addEventListener('beforetoggle', (event: ToggleEvent) => {
		if (event.newState === 'open') position();
	});
	themeSwitch.addEventListener('keydown', (event: KeyboardEvent) => {
		if (!['ArrowDown', 'ArrowUp'].includes(event.key)) return;
		event.preventDefault();
		themeSwitch.click();
	});
	themeMenu.addEventListener('toggle', (event: ToggleEvent) => {
		const open = event.newState === 'open';
		themeSwitch.setAttribute('aria-expanded', String(open));
		if (open) {
			options.find((button: HTMLButtonElement) => button.getAttribute('aria-checked') === 'true')?.focus({preventScroll: true});
			window.addEventListener('resize', position);
			window.addEventListener('scroll', position, true);
		} else {
			window.removeEventListener('resize', position);
			window.removeEventListener('scroll', position, true);
		}
	});
	themeMenu.addEventListener('keydown', (event: KeyboardEvent) => {
		if (event.key === 'Tab') { themeMenu.hidePopover(); return; }
		const index = options.indexOf(document.activeElement as HTMLButtonElement);
		const next = {ArrowDown: (index + 1) % options.length, ArrowUp: (index + options.length - 1) % options.length, Home: 0, End: options.length - 1}[event.key];
		if (next === undefined) return;
		event.preventDefault();
		options[next].focus();
	});
	themeMenu.addEventListener('click', async (event: PointerEvent) => {
		const selected = (event.target as HTMLElement).closest<HTMLButtonElement>('button')!;
		if (!selected || (themeSwitch as HTMLButtonElement).disabled) return;
		themeMenu.hidePopover();
		themeSwitch.focus();
		if (selected.getAttribute('aria-checked') === 'true') return;
		(themeSwitch as HTMLButtonElement).disabled = true;
		try {
			const response = await fetch('/v3/configs', {
				method: 'PATCH',
				headers: {'Content-Type': 'application/json'},
				body: JSON.stringify({path: 'theme.name', yaml: selected.value}),
			});
			await decodeResponse(response);
			location.reload();
		} catch (error: any) {
			(themeSwitch as HTMLButtonElement).disabled = false;
			alert('切换主题失败：' + error);
		}
	});
}
