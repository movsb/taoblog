type PreviewResponse = {
	html: string;
	diff: string;
	paths: string[];
	preview_error?: string;
};

WebAuthnAPI.prototype.beginRegistration = async function() {
	let path = `/admin/login/webauthn/register:begin`;
	let rsp = await fetch(path, {
		method: 'POST',
	});
	if (!rsp.ok) {
		throw new Error('开始注册失败：' + await rsp.text());
	}
	let options = await rsp.json();
	options.publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey);
	return options;
};

WebAuthnAPI.prototype.finishRegistration = async function(options: any) {
	let path = `/admin/login/webauthn/register:finish`;
	let rsp = await fetch(path, {
		method: 'POST',
		body: JSON.stringify(options),
	});
	if (!rsp.ok) {
		throw new Error('结束注册失败：' + await rsp.text());
	}
};

WebAuthn.prototype.register = async function() {
	let options = await this.api.beginRegistration();
	console.log('开始注册返回：', options);
	(options.publicKey)!.pubKeyCredParams = [
		{
			alg: -8,    // ed25519，我的最爱！❤️
			type: 'public-key',
		},
	];
	console.log('创建参数：', options);
	let credential = await navigator.credentials.create(options);
	if (!credential) { return null; }
	console.log('本地创建凭证：', credential);
	await this.api.finishRegistration((credential as PublicKeyCredential).toJSON());
	console.log('注册成功。');
};

class PostManagementAPI
{
	constructor() { }

	// 更新/“编辑”文章。
	// 返回更新后的。
	async updatePost(p: any, extra: any) {
		let path = `/v3/posts/${p.id}`;
		let obj: Record<string, any> = {
			post: {
				date: p.date,
				date_timezone: p.date_timezone,
				modified: p.modified,
				modified_timezone: p.modified_timezone,
				type: p.type ?? 'tweet',
				status: p.status ?? 'public',
				source: p.source,
				metas: p.metas,
				source_type: p.source_type,
				top: p.top,
				category: p.category ?? 0,
			},
			update_mask: 'source,sourceType,date,dateTimezone,type,status,modifiedTimezone,metas',
			get_post_options: {
				with_user_perms: true,
			},
		};

		if(obj.post.status == 'partial') {
			obj.update_user_perms = true;
			obj.user_perms = extra.users;
			obj.send_user_notify = extra.send_user_notify;
		}

		obj.update_top = true;
		obj.update_category = true;

		let rsp = await fetch(path, {
			method: 'PATCH',
			headers: {
				'Content-Type': 'application/json'
			},
			body: JSON.stringify(obj),
		});
		return await decodeResponse(rsp);
	}

	// 文章预览
	/**
	 * @typedef {Object} PreviewResponse
	 * @property {string} html
	 * @property {string} diff
	 * @property {string[]} paths
	 * @property {string} [preview_error]
	 *
	 * @param {number} id
	 * @param {string} type
	 * @param {string} source
	 * @param {boolean} [saveDraft]
	 * @param {number} [modifiedAt]
	 * @param {number} [draftTime]
	 * @returns {Promise<PreviewResponse>}
	 */
	static async previewPost(id: number, type: string, source: string, saveDraft: boolean = false, modifiedAt: number, draftTime: number, rendering: any = {}) {
		let path = `/v3/posts:preview`;
		let rsp = await fetch(path, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json'
			},
			body: JSON.stringify({
				id: id,
				type: type,
				source: source,
				save_draft: saveDraft,
				modified_at: modifiedAt,
				draft_time: draftTime,
				...rendering,
			})
		});
		return await decodeResponse(rsp);
	}

	static async discardPostDraft(id: any) {
		const rsp = await fetch(`/v3/posts/${id}/draft:discard`, {
			method: 'POST',
			headers: {'Content-Type': 'application/json'},
			body: JSON.stringify({}),
		});
		return await decodeResponse(rsp);
	}


	async reorderTopPosts(ids: any) {
		let path = `/v3/posts:top`;
		let rsp = await fetch(path, {
			method: 'PATCH',
			body: JSON.stringify({ ids }),
		});
		if (!rsp.ok) {
			throw new Error('保存置顶文章失败：' + await rsp.text());
		}
	}

	static async createCategory(obj: any) {
		let path = `/v3/categories`;
		let rsp = await fetch(path, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json',
			},
			body: JSON.stringify(obj),
		});
		if (!rsp.ok) {
			throw new Error('创建分类失败：' + await rsp.text());
		}
		return await rsp.json();
	}

	static async updateCategory(id: any, obj: any) {
		let path = `/v3/categories/${id}`;
		let rsp = await fetch(path, {
			method: 'PATCH',
			headers: {
				'Content-Type': 'application/json',
			},
			body: JSON.stringify(obj),
		});
		if (!rsp.ok) {
			throw new Error('更新分类失败：' + await rsp.text());
		}
		return await rsp.json();
	}

	static async updateUserSettings(obj: any, masks: any) {
		masks.settings = obj;
		let path = '/v3/settings';
		let rsp = await fetch(path, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json',
			},
			body: JSON.stringify(masks),
		});
		if (!rsp.ok) {
			throw new Error('更新设置失败：' + await rsp.text());
		}
		return await rsp.json();
	}
}
