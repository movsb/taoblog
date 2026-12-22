/**
 * @import * from '../../theme/share/auth/utils.ts';
 */

/** @type {HTMLImageElement} */
const iconImg = document.getElementById('icon') as HTMLImageElement;
iconImg.addEventListener('click', () => {
	/** @type {HTMLInputElement} */
	const file = document.getElementById('icon-file') as HTMLInputElement;
	file.onchange = async () => {
		console.log(file.files);
		if((file.files)!.length != 1) {
			return;
		}

		try {
			const url = await readFileAsDataURL((file.files)![0]);
			console.log(url);

			iconImg.src = url;
			iconImg.dataset.changed = '1';
		} catch (error: any) {
			alert('读取图标失败：' + error);
		}
	};
	file.click();
});

/** @type {HTMLFormElement} */
const formBasic = document.getElementById('form-basic') as HTMLFormElement;
formBasic.onsubmit = async (e: SubmitEvent) => {
	e.preventDefault();

	const data: { config: { name: string; description: string; home: string; icon?: string }; update_icon?: boolean } = {
		config: {
			name:           (formBasic.elements as NamedFormElements)['name'].value,
			description:    (formBasic.elements as NamedFormElements)['description'].value,
			home:           (formBasic.elements as NamedFormElements)['home'].value,
		},
	};

	const iconChanged = iconImg.dataset.changed == '1';
	if(iconChanged) {
		data.config.icon = iconImg.src;
		data.update_icon = true;
	}

	const saveBasicIcon = (document.getElementById('save-basic-icon') as HTMLElement);
	saveBasicIcon.classList.add('icon-loading');

	try {
		const rsp = await fetch(`/v3/configs/site`, {
			method: `POST`,
			body: JSON.stringify(data),
		});

		const output = await decodeResponse(rsp);

		if(iconChanged) {
			iconImg.src = output.config.icon;
			delete iconImg.dataset.changed;
		}
	} catch (e: any) {
		alert('更新失败：' + e);
	} finally {
		saveBasicIcon.classList.remove('icon-loading');
	}
};

const fontFamilyPattern = '|\\s*(?:[a-zA-Z0-9]+|"[^"]+")\\s*(,\\s*(?:[a-zA-Z0-9]+|"[^"]+")\\s*)*';
/** @type {HTMLInputElement[]} */
document.querySelectorAll<HTMLElement>('.font-pattern').forEach((input: HTMLElement) => input.setAttribute('pattern', fontFamilyPattern));

/** @type {HTMLFormElement} */
const themeForm = document.getElementById('form-theme') as HTMLFormElement;
/** @type {HTMLInputElement} */
const accentColorText = (themeForm.elements as NamedFormElements)['accent_color_text'] as HTMLInputElement;
/** @type {HTMLInputElement} */
const accentColorButton = (themeForm.elements as NamedFormElements)['accent_color_button'] as HTMLInputElement;
/** @type {HTMLInputElement} */
const accentColorColor = (themeForm.elements as NamedFormElements)['accent_color_color'] as HTMLInputElement;
/** @type {HTMLParagraphElement[]} */
const accentColorBoxes = themeForm.querySelectorAll<HTMLParagraphElement>('.color-boxes p');
const syncAccentColor = () => {
	accentColorBoxes[0].style.color = accentColorText.value;
	accentColorBoxes[1].style.color = accentColorText.value;
	accentColorColor.value = accentColorText.value;
};
syncAccentColor();
accentColorText.addEventListener('input', ()=>{
	syncAccentColor();
});
accentColorButton.addEventListener('click', () =>{
	accentColorColor.click();
});
accentColorColor.addEventListener('input', ()=>{
	accentColorText.value = accentColorColor.value;
	syncAccentColor();
});

const updateConfig = async (path: any, value: any) => {
	try {
		const pod = typeof value == 'boolean' || typeof value == 'number' || typeof value == 'string';
		const rsp = await fetch('/v3/configs', {
			method: 'PATCH',
			body: JSON.stringify({
				path: path,
				yaml: pod ? value : JSON.stringify(value),
			}),
		});
		return await decodeResponse(rsp);
	} catch (e: any) {
		alert(`path: ${path}\nerror: ${e}`);
		throw e;
	}
};

/** @type {HTMLFormElement} */
const formMenus = document.getElementById('menus-config') as HTMLFormElement;
/** @type {HTMLDivElement} */
const menusList = document.getElementById('menus-list') as HTMLDivElement;
/** @type {HTMLInputElement} */
const addMenuItemButton = document.getElementById('add-menu-item') as HTMLInputElement;
const menuRows = () => Array.from(menusList.querySelectorAll<HTMLElement>('.menu-row'));
const updateMenuMoveButtons = () => {
	const rows = menuRows();
	rows.forEach((row: HTMLElement, index: number) => {
		(row.querySelector<HTMLElement>('[data-action="up"]')! as HTMLButtonElement).disabled = index == 0;
		(row.querySelector<HTMLElement>('[data-action="down"]')! as HTMLButtonElement).disabled = index == rows.length-1;
	});
};
const createMenuRow = (item: any) => {
	const row = document.createElement('div');
	row.className = 'menu-row';
	row.dataset.items = JSON.stringify(Object.prototype.hasOwnProperty.call(item, 'items') ? item.items : null);

	const nameLabel = document.createElement('label');
	nameLabel.textContent = '名称';
	const nameInput = document.createElement('input');
	nameInput.type = 'text';
	nameInput.name = 'menu_name';
	nameInput.required = true;
	nameInput.placeholder = '名称';
	nameInput.value = item.name ?? '';
	nameLabel.append(nameInput);

	const linkLabel = document.createElement('label');
	linkLabel.textContent = '链接';
	const linkInput = document.createElement('input');
	linkInput.type = 'text';
	linkInput.name = 'menu_link';
	linkInput.required = true;
	linkInput.placeholder = '/path/';
	linkInput.value = item.link ?? '';
	linkLabel.append(linkInput);

	const blankField = document.createElement('span');
	blankField.className = 'menu-blank';
	const blankText = document.createElement('span');
	blankText.textContent = '新窗口';
	const blankToggle = document.createElement('ios-toggle');
	(blankToggle as IOSToggle).name = 'menu_blank';
	(blankToggle as HTMLInputElement).checked = !!item.blank;
	blankField.append(blankText, blankToggle);

	const actions = document.createElement('span');
	actions.className = 'menu-actions';
	for(const [action, text] of [['up', '上移'], ['down', '下移'], ['delete', '删除']]) {
		const button = document.createElement('input');
		button.type = 'button';
		button.value = text;
		button.dataset.action = action;
		button.addEventListener('click', () => {
			if(action == 'up') {
				const previous = row.previousElementSibling;
				if(previous) {
					menusList.insertBefore(row, previous);
				}
			} else if(action == 'down') {
				const next = row.nextElementSibling;
				if(next) {
					menusList.insertBefore(next, row);
				}
			} else {
				row.remove();
			}
			updateMenuMoveButtons();
		});
		actions.append(button);
	}

	row.append(nameLabel, linkLabel, blankField, actions);
	return row;
};
const appendMenuRow = (item: any) => {
	menusList.append(createMenuRow(item));
	updateMenuMoveButtons();
};
(JSON.parse((document.getElementById('menus-data') as HTMLElement).textContent) ?? []).forEach(appendMenuRow);
addMenuItemButton.addEventListener('click', () => appendMenuRow({
	name: '',
	link: '',
	blank: false,
	items: [],
}));
formMenus.onsubmit = async(e: SubmitEvent) => {
	e.preventDefault();
	if(!formMenus.reportValidity()) {
		return;
	}

	const saveIcon = (document.getElementById('save-menus-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	try {
		const menus = menuRows().map((row: HTMLElement) => ({
			name: (row.querySelector<HTMLElement>('[name="menu_name"]')! as HTMLInputElement).value,
			link: (row.querySelector<HTMLElement>('[name="menu_link"]')! as HTMLInputElement).value,
			blank: (row.querySelector<HTMLElement>('[name="menu_blank"]')! as HTMLInputElement).checked,
			items: JSON.parse((row.dataset.items)!),
		}));
		await updateConfig('menus', menus);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
themeForm.onsubmit = async(e: any) => {
	e.preventDefault();

	/** @type {string} */
	const accentColorValue = (themeForm.elements as NamedFormElements)['accent_color_text'].value as string;

	const saveIcon = (document.getElementById('save-theme-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	const requests = [
		updateConfig('theme.variables.font.family', (themeForm.elements as NamedFormElements)['font_custom'].value),
		updateConfig('theme.variables.font.mono', (themeForm.elements as NamedFormElements)['mono_custom'].value),
		updateConfig('theme.variables.font.size', (themeForm.elements as NamedFormElements)['font_size'].value),
		updateConfig('theme.variables.colors.accent', accentColorValue),
	];

	if(accentColorValue != '') {
		requests.push(updateConfig('theme.variables.colors.highlight', `rgb(from ${accentColorValue} r g b / 60%)`));
		requests.push(updateConfig('theme.variables.colors.selection', `rgb(from ${accentColorValue} r g b / 60%)`));
	}

	const responses = await Promise.allSettled(requests);

	saveIcon.classList.remove('icon-loading');
};

/** @type {HTMLFormElement} */
const formOthers = document.getElementById('others-config') as HTMLFormElement;
formOthers.onsubmit = async(e: SubmitEvent) => {
	e.preventDefault();

	const saveIcon = (document.getElementById('save-others-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('others.geo.gaode.key', (formOthers.elements as NamedFormElements)['gaode_api_key'].value),
			updateConfig('others.twitter', {
				enabled: (formOthers.elements as NamedFormElements)['twitter_enabled'].checked,
				consumer_key: (formOthers.elements as NamedFormElements)['twitter_consumer_key'].value,
				consumer_secret: (formOthers.elements as NamedFormElements)['twitter_consumer_secret'].value,
				access_token: (formOthers.elements as NamedFormElements)['twitter_access_token'].value,
				access_token_secret: (formOthers.elements as NamedFormElements)['twitter_access_token_secret'].value,
			}),
		];

		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
const formNotify = document.getElementById('notify-config') as HTMLFormElement;
formNotify.onsubmit = async(e: SubmitEvent) => {
	e.preventDefault();

	const saveIcon = (document.getElementById('save-notify-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('notify.bark.token', (formNotify.elements as NamedFormElements)['bark_token'].value),
			updateConfig('notify.mailer.server', (formNotify.elements as NamedFormElements)['mail_server'].value),
			updateConfig('notify.mailer.account', (formNotify.elements as NamedFormElements)['mail_account'].value),
			updateConfig('notify.mailer.from', (formNotify.elements as NamedFormElements)['mail_from'].value),
			updateConfig('notify.mailer.password', (formNotify.elements as NamedFormElements)['mail_password'].value),
		];
		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
const formMaintenance = document.getElementById('maintenance-config') as HTMLFormElement;
formMaintenance.onsubmit = async(e: SubmitEvent) => {
	e.preventDefault();

	const saveIcon = (document.getElementById('save-maintenance-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('maintenance.webhook.github.secret', (formMaintenance.elements as NamedFormElements)['webhook_secret'].value),
		];
		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
const formBackupR2 = document.getElementById('backup-r2-config') as HTMLFormElement;
formBackupR2.onsubmit = async(e: SubmitEvent) => {
	e.preventDefault();

	const saveIcon = (document.getElementById('save-backup-r2-icon') as HTMLElement);
	saveIcon.classList.add('icon-loading');

	try {
		await updateConfig('maintenance.backups.r2', {
			enabled: (formBackupR2.elements as NamedFormElements)['backup_r2_enabled'].checked,
			endpoint: (formBackupR2.elements as NamedFormElements)['backup_r2_endpoint'].value,
			region: (formBackupR2.elements as NamedFormElements)['backup_r2_region'].value,
			access_key_id: (formBackupR2.elements as NamedFormElements)['backup_r2_access_key_id'].value,
			access_key_secret: (formBackupR2.elements as NamedFormElements)['backup_r2_access_key_secret'].value,
			bucket_name: (formBackupR2.elements as NamedFormElements)['backup_r2_bucket_name'].value,
		});
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLDialogElement} */
const testMailDialog = document.getElementById('test-mail-dialog') as HTMLDialogElement;
/** @type {HTMLFormElement} */
const testMailForm = document.getElementById('test-mail-form') as HTMLFormElement;
const testMailStatus = (document.getElementById('test-mail-status') as HTMLElement);
const testMailSend = (document.getElementById('test-mail-send') as HTMLElement);
let testingMail = false;
(document.getElementById('test-mail') as HTMLElement).onclick = () => {
	if (!testingMail) {
		testMailStatus.textContent = '';
	}
	testMailDialog.showModal();
};
(document.getElementById('test-mail-close') as HTMLElement).onclick = () => testMailDialog.close();
testMailForm.onsubmit = async (e: SubmitEvent) => {
	e.preventDefault();
	if (testingMail) return;
	testingMail = true;
	(testMailSend as HTMLButtonElement).disabled = true;
	testMailStatus.textContent = '正在连接邮件服务器并发送，请稍候...';
	testMailStatus.setAttribute('aria-busy', 'true');
	const to = (testMailForm.elements as NamedFormElements)['to'].value.trim();
	try {
		const response = await fetch(new URL('config/test-mail', location.href), {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({
				to,
				config: {
					server: (formNotify.elements as NamedFormElements)['mail_server'].value,
					account: (formNotify.elements as NamedFormElements)['mail_account'].value,
					password: (formNotify.elements as NamedFormElements)['mail_password'].value,
					from: (formNotify.elements as NamedFormElements)['mail_from'].value,
				},
			}),
		});
		const result = await response.json();
		if (!response.ok) throw new Error(result.error || '请求失败');
		testMailStatus.textContent = `发送成功：邮件服务器已接受发往 ${to} 的测试邮件，请检查收件箱或垃圾邮件。`;
	} catch (error: any) {
		testMailStatus.textContent = `发送失败：${error.message || error}`;
	} finally {
		testingMail = false;
		(testMailSend as HTMLButtonElement).disabled = false;
		testMailStatus.setAttribute('aria-busy', 'false');
	}
};

const testR2Dialog = (document.getElementById('test-r2-dialog') as HTMLElement);
const testR2Status = (document.getElementById('test-r2-status') as HTMLElement);
const testR2Results = (document.getElementById('test-r2-results') as HTMLElement);
const testR2Run = (document.getElementById('test-r2-run') as HTMLElement);
let testingR2 = false;
(document.getElementById('test-r2') as HTMLElement).onclick = () => (testR2Dialog as HTMLDialogElement).showModal();
(document.getElementById('test-r2-close') as HTMLElement).onclick = () => (testR2Dialog as HTMLDialogElement).close();
(document.getElementById('test-r2-form') as HTMLElement).onsubmit = async (e: SubmitEvent) => {
	e.preventDefault();
	if (testingR2) return;
	testingR2 = true;
	(testR2Run as HTMLButtonElement).disabled = true;
	testR2Results.replaceChildren();
	testR2Status.textContent = '正在验证上传、列表和下载，请稍候...';
	testR2Status.setAttribute('aria-busy', 'true');
	try {
		const config: Record<string, any> = {};
		for (const name of ['endpoint', 'region', 'access_key_id', 'access_key_secret', 'bucket_name']) {
			config[name] = (formBackupR2.elements as NamedFormElements)[`backup_r2_${name}`].value;
		}
		const response = await fetch(new URL('config/test-r2', location.href), {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ config }),
		});
		const result = await response.json();
		for (const step of result.steps || []) {
			const item = document.createElement('li');
			item.textContent = `${step.name}：${step.ok ? '成功' : '失败'}${step.error ? `（${step.error}）` : ''}`;
			testR2Results.append(item);
		}
		if (!response.ok) throw new Error(result.error || '请求失败');
		testR2Status.textContent = result.ok ? '全部测试通过，测试对象已清理。' : `测试未全部通过，请查看各项结果。测试对象：${result.key}`;
	} catch (error: any) {
		testR2Status.textContent = `测试失败：${error.message || error}`;
	} finally {
		testingR2 = false;
		(testR2Run as HTMLButtonElement).disabled = false;
		testR2Status.setAttribute('aria-busy', 'false');
	}
};
