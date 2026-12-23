/**
 * @import * from '../../theme/share/auth/utils.js';
 */

/** @type {HTMLImageElement} */
const iconImg = document.getElementById('icon');
iconImg.addEventListener('click', () => {
	/** @type {HTMLInputElement} */
	const file = document.getElementById('icon-file');
	file.onchange = async () => {
		console.log(file.files);
		if(file.files.length != 1) {
			return;
		}

		try {
			const url = await readFileAsDataURL(file.files[0]);
			console.log(url);

			iconImg.src = url;
			iconImg.dataset.changed = '1';
		} catch (error) {
			alert('读取图标失败：' + error);
		}
	};
	file.click();
});

/** @type {HTMLFormElement} */
const formBasic = document.getElementById('form-basic');
formBasic.onsubmit = async (e) => {
	e.preventDefault();

	const data = {
		config: {
			name:           formBasic.elements['name'].value,
			description:    formBasic.elements['description'].value,
			home:           formBasic.elements['home'].value,
		},
	};

	const iconChanged = iconImg.dataset.changed == '1';
	if(iconChanged) {
		data.config.icon = iconImg.src;
		data.update_icon = true;
	}

	const saveBasicIcon = document.getElementById('save-basic-icon');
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
	} catch (e) {
		alert('更新失败：' + e);
	} finally {
		saveBasicIcon.classList.remove('icon-loading');
	}
};

const fontFamilyPattern = '|\\s*(?:[a-zA-Z0-9]+|"[^"]+")\\s*(,\\s*(?:[a-zA-Z0-9]+|"[^"]+")\\s*)*';
/** @type {HTMLInputElement[]} */
document.querySelectorAll('.font-pattern').forEach(input => input.setAttribute('pattern', fontFamilyPattern));

/** @type {HTMLFormElement} */
const themeForm = document.getElementById('form-theme');
/** @type {HTMLInputElement} */
const accentColorText = themeForm.elements['accent_color_text'];
/** @type {HTMLInputElement} */
const accentColorButton = themeForm.elements['accent_color_button'];
/** @type {HTMLInputElement} */
const accentColorColor = themeForm.elements['accent_color_color'];
/** @type {HTMLParagraphElement[]} */
const accentColorBoxes = themeForm.querySelectorAll('.color-boxes p');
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

const updateConfig = async (path, value) => {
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
	} catch (e) {
		alert(`path: ${path}\nerror: ${e}`);
		throw e;
	}
};

/** @type {HTMLFormElement} */
const formMenus = document.getElementById('menus-config');
/** @type {HTMLDivElement} */
const menusList = document.getElementById('menus-list');
/** @type {HTMLInputElement} */
const addMenuItemButton = document.getElementById('add-menu-item');
const menuRows = () => Array.from(menusList.querySelectorAll('.menu-row'));
const updateMenuMoveButtons = () => {
	const rows = menuRows();
	rows.forEach((row, index) => {
		row.querySelector('[data-action="up"]').disabled = index == 0;
		row.querySelector('[data-action="down"]').disabled = index == rows.length-1;
	});
};
const createMenuRow = (item) => {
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
	blankToggle.name = 'menu_blank';
	blankToggle.checked = !!item.blank;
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
const appendMenuRow = (item) => {
	menusList.append(createMenuRow(item));
	updateMenuMoveButtons();
};
(JSON.parse(document.getElementById('menus-data').textContent) ?? []).forEach(appendMenuRow);
addMenuItemButton.addEventListener('click', () => appendMenuRow({
	name: '',
	link: '',
	blank: false,
	items: [],
}));
formMenus.onsubmit = async(e) => {
	e.preventDefault();
	if(!formMenus.reportValidity()) {
		return;
	}

	const saveIcon = document.getElementById('save-menus-icon');
	saveIcon.classList.add('icon-loading');

	try {
		const menus = menuRows().map(row => ({
			name: row.querySelector('[name="menu_name"]').value,
			link: row.querySelector('[name="menu_link"]').value,
			blank: row.querySelector('[name="menu_blank"]').checked,
			items: JSON.parse(row.dataset.items),
		}));
		await updateConfig('menus', menus);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
themeForm.onsubmit = async(e) => {
	e.preventDefault();

	/** @type {string} */
	const accentColorValue = themeForm.elements['accent_color_text'].value;

	const saveIcon = document.getElementById('save-theme-icon');
	saveIcon.classList.add('icon-loading');

	const requests = [
		updateConfig('theme.variables.font.family', themeForm.elements['font_custom'].value),
		updateConfig('theme.variables.font.mono', themeForm.elements['mono_custom'].value),
		updateConfig('theme.variables.font.size', themeForm.elements['font_size'].value),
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
const formOthers = document.getElementById('others-config');
formOthers.onsubmit = async(e) => {
	e.preventDefault();

	const saveIcon = document.getElementById('save-others-icon');
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('others.geo.gaode.key', formOthers.elements['gaode_api_key'].value),
			updateConfig('others.twitter', {
				enabled: formOthers.elements['twitter_enabled'].checked,
				consumer_key: formOthers.elements['twitter_consumer_key'].value,
				consumer_secret: formOthers.elements['twitter_consumer_secret'].value,
				access_token: formOthers.elements['twitter_access_token'].value,
				access_token_secret: formOthers.elements['twitter_access_token_secret'].value,
			}),
		];

		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
const formNotify = document.getElementById('notify-config');
formNotify.onsubmit = async(e) => {
	e.preventDefault();

	const saveIcon = document.getElementById('save-notify-icon');
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('notify.bark.token', formNotify.elements['bark_token'].value),
			updateConfig('notify.mailer.server', formNotify.elements['mail_server'].value),
			updateConfig('notify.mailer.account', formNotify.elements['mail_account'].value),
			updateConfig('notify.mailer.from', formNotify.elements['mail_from'].value),
			updateConfig('notify.mailer.password', formNotify.elements['mail_password'].value),
		];
		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLFormElement} */
const formMaintenance = document.getElementById('maintenance-config');
formMaintenance.onsubmit = async(e) => {
	e.preventDefault();

	const saveIcon = document.getElementById('save-maintenance-icon');
	saveIcon.classList.add('icon-loading');

	try {
		const requests = [
			updateConfig('maintenance.webhook.github.secret', formMaintenance.elements['webhook_secret'].value),
		];
		const responses = await Promise.allSettled(requests);
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

document.querySelectorAll('.file-sync-config').forEach(form => {
	const saveButton = form.querySelector('[type="submit"]');
	const saveIcon = form.querySelector('.save-icon');
	const status = form.querySelector('.save-status');
	let saving = false;
	form.onsubmit = async (e) => {
		e.preventDefault();
		if (saving || !form.reportValidity()) return;
		saving = true;
		saveButton.disabled = true;
		saveIcon.classList.add('icon-loading');
		status.textContent = '正在保存…';
		try {
			await updateConfig(`site.sync.${form.dataset.provider}`, {
				Enabled: form.elements['enabled'].checked,
				Endpoint: form.elements['endpoint']?.value.trim() ?? '',
				Region: form.elements['region'].value.trim(),
				AccessKeyID: form.elements['access_key_id'].value.trim(),
				AccessKeySecret: form.elements['access_key_secret'].value,
				BucketName: form.elements['bucket_name'].value.trim(),
			});
			status.textContent = '已保存，需要重启服务后生效。';
		} catch (error) {
			status.textContent = '保存失败，请重试。';
		} finally {
			saving = false;
			saveButton.disabled = false;
			saveIcon.classList.remove('icon-loading');
		}
	};
});

/** @type {HTMLFormElement} */
const formBackupR2 = document.getElementById('backup-r2-config');
formBackupR2.onsubmit = async(e) => {
	e.preventDefault();

	const saveIcon = document.getElementById('save-backup-r2-icon');
	saveIcon.classList.add('icon-loading');

	try {
		await updateConfig('maintenance.backups.r2', {
			enabled: formBackupR2.elements['backup_r2_enabled'].checked,
			endpoint: formBackupR2.elements['backup_r2_endpoint'].value,
			region: formBackupR2.elements['backup_r2_region'].value,
			access_key_id: formBackupR2.elements['backup_r2_access_key_id'].value,
			access_key_secret: formBackupR2.elements['backup_r2_access_key_secret'].value,
			bucket_name: formBackupR2.elements['backup_r2_bucket_name'].value,
		});
	} finally {
		saveIcon.classList.remove('icon-loading');
	}
};

/** @type {HTMLDialogElement} */
const testMailDialog = document.getElementById('test-mail-dialog');
/** @type {HTMLFormElement} */
const testMailForm = document.getElementById('test-mail-form');
const testMailStatus = document.getElementById('test-mail-status');
const testMailSend = document.getElementById('test-mail-send');
let testingMail = false;
document.getElementById('test-mail').onclick = () => {
	if (!testingMail) {
		testMailStatus.textContent = '';
	}
	testMailDialog.showModal();
};
document.getElementById('test-mail-close').onclick = () => testMailDialog.close();
testMailForm.onsubmit = async (e) => {
	e.preventDefault();
	if (testingMail) return;
	testingMail = true;
	testMailSend.disabled = true;
	testMailStatus.textContent = '正在连接邮件服务器并发送，请稍候...';
	testMailStatus.setAttribute('aria-busy', 'true');
	const to = testMailForm.elements['to'].value.trim();
	try {
		const response = await fetch(new URL('config/test-mail', location.href), {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({
				to,
				config: {
					server: formNotify.elements['mail_server'].value,
					account: formNotify.elements['mail_account'].value,
					password: formNotify.elements['mail_password'].value,
					from: formNotify.elements['mail_from'].value,
				},
			}),
		});
		const result = await response.json();
		if (!response.ok) throw new Error(result.error || '请求失败');
		testMailStatus.textContent = `发送成功：邮件服务器已接受发往 ${to} 的测试邮件，请检查收件箱或垃圾邮件。`;
	} catch (error) {
		testMailStatus.textContent = `发送失败：${error.message || error}`;
	} finally {
		testingMail = false;
		testMailSend.disabled = false;
		testMailStatus.setAttribute('aria-busy', 'false');
	}
};

const testStorageDialog = document.getElementById('test-storage-dialog');
const testStorageStatus = document.getElementById('test-storage-status');
const testStorageResults = document.getElementById('test-storage-results');
const testStorageRun = document.getElementById('test-storage-run');
let testingStorage = false;
let storageTestSource = null;
const openStorageTest = (form, name) => {
	if (testingStorage) return;
	storageTestSource = form;
	document.getElementById('test-storage-title').textContent = `测试 ${name} 接口`;
	testStorageStatus.textContent = '';
	testStorageResults.replaceChildren();
	testStorageDialog.showModal();
};
document.querySelectorAll('.test-storage').forEach(button => {
	button.onclick = () => {
		const form = button.closest('form');
		openStorageTest(form, form.dataset.name);
	};
});
document.getElementById('test-storage-close').onclick = () => testStorageDialog.close();
document.getElementById('test-storage-form').onsubmit = async (e) => {
	e.preventDefault();
	if (testingStorage || !storageTestSource) return;
	testingStorage = true;
	testStorageRun.disabled = true;
	testStorageResults.replaceChildren();
	testStorageStatus.textContent = '正在验证上传、列表和下载，请稍候...';
	testStorageStatus.setAttribute('aria-busy', 'true');
	try {
		const config = {};
		for (const name of ['endpoint', 'region', 'access_key_id', 'access_key_secret', 'bucket_name']) {
			config[name] = storageTestSource.elements[`${storageTestSource.dataset.fieldPrefix ?? ''}${name}`]?.value ?? '';
		}
		const path = `config/test-storage/${storageTestSource.dataset.provider}`;
		const response = await fetch(new URL(path, location.href), {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ config }),
		});
		const result = await response.json();
		for (const step of result.steps || []) {
			const item = document.createElement('li');
			item.textContent = `${step.name}：${step.ok ? '成功' : '失败'}${step.error ? `（${step.error}）` : ''}`;
			testStorageResults.append(item);
		}
		if (!response.ok) throw new Error(result.error || '请求失败');
		testStorageStatus.textContent = result.ok ? '全部测试通过，测试对象已清理。' : `测试未全部通过，请查看各项结果。测试对象：${result.key}`;
	} catch (error) {
		testStorageStatus.textContent = `测试失败：${error.message || error}`;
	} finally {
		testingStorage = false;
		testStorageRun.disabled = false;
		testStorageStatus.setAttribute('aria-busy', 'false');
	}
};
