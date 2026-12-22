const commentHTML = `<div id="comments">
<!--评论标题 -->
<div id="comment-title">
	评论
	<span class="item"><span class="total">0</span></span>
	<a class="post-comment item pointer" aria-expanded="false" aria-controls="comment-form-div" onclick="comment.toggle_reply(0)">发表评论</a>
	<span class="right item login-panel">
		<a class="sign-in pointer" onclick="comment.login()">登录</a>
		<span class="sign-out"><span class="login-name"></span>(<a class="pointer" onclick="comment.logout()">登出</a>)</span>
	</span>
</div>
<!-- 评论列表  -->
<ol id="comment-list"></ol>
<!-- 评论功能区  -->
<div class="comment-func">
	<div>还没有用户发表过评论，我要<a class="post-comment pointer" aria-expanded="false" aria-controls="comment-form-div" onclick="comment.toggle_reply(0)">发表评论</a>。</div>
</div>
<!-- 评论框 -->
<div id="comment-form-div">
	<form id="comment-form">
		<div class="content-area">
			<textarea class="overlay" id="comment-content" rows="3" name="source" wrap="on" aria-label="评论内容" placeholder="写下你的评论…" required></textarea>
			<div class="overlay" id="comment-preview" style="display: none;"></div>
		</div>
		<div class="editor-footer">
			<button type="button" class="editor-identity" aria-label="编辑评论者信息" aria-expanded="false" aria-controls="comment-fields" onclick="comment.toggleIdentity();">
				<span class="editor-avatar"><img src="/v3/avatar/0" width="32" height="32" alt=""><span class="avatar-edit">编辑</span></span>
				<span class="editor-name">昵称</span>
			</button>
			<div class="editor-actions">
				<button type="button" id="comment-show-preview" aria-pressed="false" aria-controls="comment-preview">预览</button>
				<input type="submit" id="comment-submit" value="发表">
			</div>
		</div>
		<div class="fields" id="comment-fields" hidden>
			<input type="text" name="author" aria-label="昵称" placeholder="昵称" required>
			<input type="email" name="email" aria-label="邮箱（不公开）" placeholder="邮箱（不公开）" required>
			<input type="url" name="url" aria-label="网站（选填）" placeholder="网站（选填）">
		</div>
	</form>
</div>
</div>
`;

class CommentAPI
{
	declare _postID: any;

	constructor(postID: any) {
		this._postID = postID;
	}

	_normalize(c: any) {
		if (c.id == undefined) {
			throw "评论编号无效。";
		}

		c.id = +c.id;
		c.post_id = +c.post_id;

		c.parent = +(c.parent ?? 0);
		c.root = +(c.root ?? 0);

		c.author = c.author ?? '';
		c.email = c.email ?? '';
		c.url = c.url ?? '';
		c.ip = c.ip ?? '';
		c.source_type = c.source_type ?? 'plain';
		c.source = c.source || (c.source_type == 'plain' ? c.content : c.source);

		c.date = +(c.date ?? 0);
		c.modified = +(c.modified ?? 0);
		c.date_fuzzy = c.date_fuzzy ?? '';
		c.date_timezone = c.date_timezone ?? '';
		c.modified_timezone = c.modified_timezone ?? '';

		c.user_id = c.user_id ?? 0;
		c.geo_location = c.geo_location ?? '';
		c.can_edit = c.can_edit ?? false;
		c.avatar = +(c.avatar ?? 0);

		return c;
	}

	// 创建一条评论。
	async createComment(bodyObj: any) {
		let path = `/v3/posts/${this._postID}/comments`;
		let rsp = await fetch(path, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json'
			},
			body: JSON.stringify(bodyObj)
		});
		if (!rsp.ok) {
			throw new Error('发表失败：' + (await rsp.json()).message);
		}
		let c = await rsp.json();
		return this._normalize(c);
	}

	// 更新/“编辑”一条已有评论。
	// 返回更新后的评论项。
	// 参数：id        - 评论编号
	// 参数：source    - 评论 markdown 原文
	async updateComment(id: any, modified: any, source: any) {
		let path = `/v3/comments/${id}`;
		let rsp = await fetch(path, {
			method: 'PATCH',
			headers: {
				'Content-Type': 'application/json'
			},
			body: JSON.stringify({
				comment: {
					source_type: 'markdown',
					source: source,
					modified: modified.time,
					modified_timezone: modified.zone,
				},
				update_mask: 'source,sourceType,modified'
			})
		});
		if (!rsp.ok) { throw new Error('更新失败：' + (await rsp.json()).message); }
		let c = await rsp.json();
		return this._normalize(c);
	}

	// 返回头像链接。
	avatarURLOf(ephemeral: any) {
		return `/v3/avatar/${ephemeral}`;
	}

	// 删除一条评论。
	async deleteComment(id: any) {
		let path = `/v3/comments/${id}`;
		let rsp = await fetch(path, { method: 'DELETE' });
		if (!rsp.ok) {throw new Error(await rsp.text()); }
	}

	// 评论预览。
	async previewComment(postID: any, source: any) {
		let path = `/v3/comments:preview`;
		let rsp = await fetch(path, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json'
			},
			body: JSON.stringify({
				markdown: source,
				post_id: postID,
			})
		});
		if (!rsp.ok) {
			throw new Error((await rsp.json()).message);
		}
		return await rsp.json();
	}
}

// 代表一个用来操作评论项的类（即 #comment-N）。
class CommentNodeUI {
	declare _node: HTMLElement;

	// 参数 node 可以是 id 或者 html 节点。
	constructor(node_or_id: any) {
		if (node_or_id instanceof HTMLElement) {
			this._node = node_or_id;
		} else if (typeof node_or_id == 'number') {
			let node = document.querySelector<HTMLElement>(`#comment-${node_or_id}`)!;
			if (!node) throw new Error('未找到此评论：' + String(node_or_id));
			this._node = node;
		} else {
			throw new Error('初始参数类型不正确。');
		}
	}

	static createElem(c: any, gen: any) {
		let div = document.createElement('div');
		div.innerHTML = gen(c);
		return div.firstElementChild;
	}

	get elemContent()   { return this._node.querySelector<HTMLElement>(':scope > .comment-content')!; }
	get htmlID()        { return this._node.id; }
	get htmlNode()      { return this._node; }
	get replyList()     { return this._node.querySelector<HTMLElement>(`:scope .comment-replies`)!; }

	setContent(html: any) { this.elemContent.innerHTML = html; }
	locate() { this._node.scrollIntoView({behavior: 'smooth'}); }
	remove() { this.htmlNode.remove(); }

	setEdited(edited: any) {
		const time = this._node.querySelector<HTMLElement>('time')!;
		time.classList.toggle('edited', edited);
	}
}

// 预览管理对象。
class CommentPreviewUI {
	declare _generated: boolean;
	declare _toggleContent: any;

	constructor(toggleContent: any) {
		this._generated = false;
		this._toggleContent = toggleContent;
	}

	get button()        { return (document.getElementById('comment-show-preview') as HTMLElement); }
	get container()     { return (document.getElementById('comment-preview') as HTMLElement); }

	get checked()       { return this.button.getAttribute('aria-pressed') === 'true'; }

	on(callback: any) {
		this.button.addEventListener('click', function(this: CommentPreviewUI) {
			if (!this.checked) {
				this.clear();
				this.show(true);
				return callback();
			} else {
				this.show(false);
			}
		}.bind(this));
	}

	setHTML(html: any)   {
		this.container.innerHTML = html;
		this._generated = true;
	}
	setError(text: any)  {
		let p = document.createElement('div');
		p.style.color = 'red';
		p.innerText = text;
		this.setHTML(p.outerHTML);
		this._generated = true;
	}
	clear() {
		this.container.innerText = '';
		this._generated = false;
		setTimeout(function(this: CommentPreviewUI) {
			if (!this._generated) {
				this.container.innerText = '请稍等...';
			}
		}.bind(this), 500);
	}
	show(yes: any) {
		this._toggleContent(!yes);
		this.container.style.display = yes ? 'block' : 'none';
		this.button.setAttribute('aria-pressed', String(yes));
		this.button.textContent = yes ? '编辑' : '预览';
	}
}

class CommentFormUI {
	declare _form: HTMLFormElement;
	declare _stashedContent: string;

	constructor() {
		this._form = ((document.getElementById('comment-form') as HTMLElement) as HTMLFormElement);
		this._stashedContent = "";
	}

	get elemAuthor()    { return this._form['author'];  }
	get elemEmail()     { return this._form['email'];   }
	get elemURL()       { return this._form['url'];     }
	get elemSource()    { return this._form['source'];  }

	get author()    { return this.elemAuthor.value;     }
	get email()     { return this.elemEmail.value;      }
	get url()       { return this.elemURL.value;        }
	get source()    { return this.elemSource.value;     }

	set author(v: any)   { this.elemAuthor.value = v;        }
	set email(v: any)    { this.elemEmail.value = v;         }
	set url(v: any)      { this.elemURL.value = v;           }
	set source(v: any)   { this.elemSource.value = v;        }

	save() {
		let commenter = {
			author: this.author,
			email:  this.email,
			url:    this.url,
		};
		let json = JSON.stringify(commenter);
		window.localStorage.setItem('commenter', json);
	}

	restore() {
		let c = JSON.parse(window.localStorage.getItem('commenter') || '{}');
		this.author = c.author ?? c.name ?? '';
		this.email = c.email ?? '';
		this.url = c.url ?? '';
	}

	// 点击按钮或通过键盘提交评论时要做的事儿。
	// NOTE：如果表单内容不合法，不会触发 callback。
	submit(callback: any) {
		let submit = document.querySelector<HTMLButtonElement>('#comment-submit')!;
		this._form.addEventListener('submit', async (e: SubmitEvent) => {
			e.preventDefault();
			e.stopPropagation();
			if (submit.disabled) { return; }
			if (this._form.reportValidity && !this._form.reportValidity()) {
				console.log('表单内容不合法。');
				return;
			}
			submit.disabled = true;
			try {
				await callback();
			} catch (error: any) {
				alert(error);
			} finally {
				submit.disabled = false;
			}
		});
	}

	stashContent() {
		this._stashedContent = this.source;
	}
	popContent() {
		this.source = this._stashedContent;
	}
}

class CommentListUI {
	declare _count: number;
	declare _comments: Record<string, any>;

	constructor() {
		// 从 API 获取的总评论数。
		this._count = 0;

		// 所有的原始评论对象。
		// 缓存起来是为了再编辑。
		this._comments = {};
	}

	get comments()  { return this._comments; }

	get root()      { return document.querySelector<HTMLElement>('#comment-list')!; }
	get count()     { return this._count; }
	set count(n: number)    {
		this._count = n;
		this._updateStats();
	}

	// to: 父评论 ID（0 代表顶级评论）
	_append(to: any, rawComment: any, before: any) {
		let parent = this.root;
		if (to != 0) {
			parent = new CommentNodeUI(to).replyList;
		}
		let elem = CommentNodeUI.createElem(rawComment,
			comment.gen_comment_item.bind(comment) // TODO 这是个全局变量
		);

		if (before) {
			parent.prepend((elem)!);
		} else {
			parent.appendChild((elem)!);
		}

		((elem)! as HTMLElement).style.display = 'block';

		this._comments[rawComment.id] = rawComment;
	}

	_updateStats() {
		let total = document.querySelector<HTMLElement>('#comment-title .total')!;
		total.innerText = String(this._count);
	}

	// 插入评论列表。
	// 注意：评论必须是严格排序的，否则插入顺序可能乱？？？
	// 更新：插入顺序，新的评论始终在上面，不管是父、子评论。
	insert(comments_or_comment: any) {
		if (Array.isArray(comments_or_comment)) {
			let comments = comments_or_comment;
			let recurse = (id: any) => {
				let children = comments.filter((c: any) => c.parent == id);

				// 新的插前面。
				children.sort((a: any,b: any) => (id == 0 ? -1 : +1)*(a.date - b.date));

				children.forEach((c: any) => {
					this._append(id, c, false);
					recurse(c.id);
				});
			};

			recurse(0);
		} else {
			let comment = comments_or_comment;
			this._append(comment.parent, comment, comment.parent == 0);
			this._count         += 1;
		}

		this._updateStats();
	}

	update(comment: any) {
		let ui = new CommentNodeUI(comment.id);
		ui.setContent(comment.content);
		ui.setEdited(comment.date != comment.modified);
		this._comments[comment.id] = comment;
	}

	remove(id: any) {
		let ui = new CommentNodeUI(id);
		this._count--;
		// TODO 不确定是删除了子/顶级评论
		ui.remove();
		delete(this._comments[id]);
		this._updateStats();
	}
}

class CommentManager {
	declare post_id: any;
	declare being_replied: number;
	declare being_edited: number;
	declare api: CommentAPI;
	declare preview: CommentPreviewUI;
	declare form: CommentFormUI;
	declare list: CommentListUI;
	declare _avatarVersion: any;
	declare _editorScrollFrame: number;

	constructor(postID: any) {
		this.post_id = postID;

		this.being_replied = 0; // 正在回复的评论。
		this.being_edited = 0; // 正在被编辑的 ID，仅编辑时有效，> 0 时有效

		this.api = new CommentAPI(this.post_id);

		// 预览操作对象。
		this.preview = new CommentPreviewUI((show: any) => {
			this.showContent(show);
		});

		// 表单管理对象。
		this.form = new CommentFormUI();

		// 列表管理对象
		this.list = new CommentListUI();
	}
	init() {
		let self = this;

		this.form.submit(async () => {
			try {
				self.setStates({ submitting: true });
				if (self.being_edited > 0) {
					await self.updateComment();
				} else {
					await self.createComment();
				}
			} catch (e: any) {
				alert(e);
			} finally {
				self.setStates({ submitted: true });
			}
		});

		this.preview.on(this.showPreview.bind(this));
		this.form._form.addEventListener('focusin', () => this.scheduleEditorScroll());
		// 软键盘会缩小 visual viewport，但不一定触发布局视口的 resize。
		(window.visualViewport ?? window).addEventListener('resize', () => this.scheduleEditorScroll());
		const source = this.form.elemSource;
		source.addEventListener('input', () => this.resizeEditor());
		// Tab 和自动缩进的回退路径可能只修改 value，不触发 input。
		source.addEventListener('keydown', () => requestAnimationFrame(() => this.resizeEditor()));
		let editorWidth = 0;
		new ResizeObserver(([entry]: ResizeObserverEntry[]) => {
			if (entry.contentRect.width === editorWidth) return;
			editorWidth = entry.contentRect.width;
			this.resizeEditor();
		}).observe(source);

		let avatarTimer: any;
		this.form.elemEmail.addEventListener('input', () => {
			clearTimeout(avatarTimer);
			avatarTimer = setTimeout(() => this.updateIdentity(), 350);
		});
		this.form.elemAuthor.addEventListener('input', () => this.updateIdentity(false));
		this.form._form.addEventListener('invalid', (e: Event) => {
			if ((e.target as HTMLElement).closest<HTMLElement>('.fields')!) this.toggleIdentity(true);
		}, true);


		window.addEventListener('keyup', (e: KeyboardEvent) => {
			if (e.key === 'Escape') this.hide();
		});

		this.preload();

		new TextareaWithTab(this.form.elemSource)

		this.updateLoginName();
	}

	updateLoginName() {
		const nickName = TaoBlog.getNickname();
		if(nickName != '') {
			const elem = document.querySelector<HTMLElement>('#comments .login-name')!;
			elem.textContent = nickName;
		}
	}

	preload() {
		let comments = TaoBlog.comments;
		this.list.count = comments.length;
		for (let i=0; i<comments.length; i++) {
			comments[i] = this.api._normalize(comments[i]);
		}
		this.list.insert(comments);
		this.toggle_post_comment_button();
	}

	setContent(value: any) {
		let content = document.querySelector<HTMLInputElement>('#comment-content')!;
		content.value = value;
		this.resizeEditor();
	}
	resizeEditor() {
		const source = this.form.elemSource;
		if (!source.getClientRects().length) return;
		source.style.height = 'auto';
		source.style.height = `${source.scrollHeight}px`;
	}
	clearContent() {
		this.setContent("");
	}
	showContent(yes: any) {
		let elem = document.querySelector<HTMLElement>('#comment-content')!;
		elem.style.display = yes ? 'block' : 'none';
		if (yes) {
			this.resizeEditor();
			this.focus();
		}
	}

	hide() {
		this.showCommentBox(false);
	}
	// show         是否显示评论框
	// callback     显示/隐藏完成后的回调函数
	// options
	//      allowEditingInfo    是否允许编辑评论者的信息
	showCommentBox(show: any, callback?: any, options?: any) {
		let box = (document.getElementById('comment-form-div') as HTMLElement);
		if (!show && (box.style.display == '' || box.style.display == 'none')) {
			return;
		}

		document.querySelectorAll<HTMLElement>('#comments .post-comment').forEach((link: HTMLElement) => {
			link.textContent = '发表评论';
			link.setAttribute('aria-expanded', 'false');
		});
		document.querySelectorAll<HTMLElement>('#comment-list .reply-comment').forEach((link: HTMLElement) => {
			link.textContent = '回复';
			link.setAttribute('aria-expanded', 'false');
		});

		document.querySelectorAll<HTMLElement>('#comment-list .edit-comment').forEach((link: HTMLElement) => {
			link.textContent = '编辑';
			link.setAttribute('aria-expanded', 'false');
		});

		if(show) {
			const targetID = this.being_edited > 0 ? this.being_edited : this.being_replied;
			const target = targetID > 0
				? document.querySelector<HTMLElement>(`#comment-${targetID} > .comment-replies`)!
				: (document.getElementById('comment-list') as HTMLElement);
			target.before(box);
			if (targetID > 0) {
				const action = this.being_edited > 0 ? '.edit-comment' : '.reply-comment';
				const link = document.querySelector<HTMLElement>(`#comment-${targetID} > .toolbar ${action}`)!;
				link.textContent = '收起';
				link.setAttribute('aria-expanded', 'true');
			} else {
				document.querySelectorAll<HTMLElement>('#comments .post-comment').forEach((link: HTMLElement) => {
					link.textContent = '收起';
					link.setAttribute('aria-expanded', 'true');
				});
			}
			box.style.display = 'block';
		} else {
			box.style.display = 'none';
		}

		if (show) {
			if (typeof options != 'object') {
				options = {};
			}

			// 编辑框是否可编辑？
			const inputs = ((selectors: string[]) => selectors.map((selector: string) => document.querySelector<HTMLElement>(`#comment-form .fields ${selector}`)!))([
				'input[name=author]',
				'input[name=email]',
				'input[name=url]',
			]);
			let allowEditingInfo = options.allowEditingInfo ?? true;
			inputs.forEach((input: HTMLElement) => input.style.display = allowEditingInfo ? 'block' : 'none');

			// 编辑框初始值
			// 设置已保存的作者/邮箱/网址,其实只需要在页面加载完成后设置一次即可，是嘛？
			{
				this.form.restore();

				inputs.forEach((input: HTMLElement) => (input as HTMLInputElement).disabled = !allowEditingInfo);

				// 新发表，使用登录用户信息。
				if (this.being_edited <= 0) {
					const userID = TaoBlog.getUserID();
					const nickname = TaoBlog.getNickname();
					if (userID > 0) {
						this.form.author = nickname;
						this.form.email = '';
						this.form.url = '';
						inputs.forEach((input: HTMLElement) => {
							input.style.display = 'none';
							(input as HTMLInputElement).disabled = true;
						});
					}
				}

				// 其它时候（未提交之前）不应该修改编辑的内容
				if (this.being_edited > 0) {
					this.setContent(this.list.comments[this.being_edited].source);
				}
			}

			(box.querySelector<HTMLElement>('.editor-identity')! as HTMLButtonElement).disabled = !allowEditingInfo || TaoBlog.getUserID() > 0;
			this.toggleIdentity(false);
			this.updateIdentity();
			this.resizeEditor();
			this.focus();
		}
	}
	toggleIdentity(show: any) {
		const fields = (document.getElementById('comment-fields') as HTMLElement);
		fields.hidden = !(show ?? fields.hidden);
		document.querySelector<HTMLElement>('.editor-identity')!.setAttribute('aria-expanded', String(!fields.hidden));
	}
	async updateIdentity(updateAvatar: boolean = true) {
		const edited = this.being_edited > 0 ? this.list.comments[this.being_edited] : null;
		document.querySelector<HTMLElement>('.editor-name')!.textContent = (edited?.author ?? this.form.author).trim() || '昵称';
		if (!updateAvatar) return;
		if (edited) {
			this._avatarVersion = (this._avatarVersion ?? 0) + 1;
			document.querySelector<HTMLImageElement>('.editor-avatar img')!.src = this.api.avatarURLOf(edited.avatar);
			return;
		}
		const email = this.form.email.trim();
		const version = this._avatarVersion = (this._avatarVersion ?? 0) + 1;
		const avatar = document.querySelector<HTMLImageElement>('.editor-avatar img')!;
		avatar.src = '/v3/avatar/0';
		if (email && !this.form.elemEmail.validity.valid) return;
		try {
			const response = await fetch('/v3/avatar:resolve', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ email }),
			});
			if (!response.ok) return;
			const result = await response.json();
			if (version === this._avatarVersion) avatar.src = result.url;
		} catch (_: any) { /* 保留默认头像，信息编辑不受网络影响。 */ }
	}

	toggle_post_comment_button(show?: any) {
		let root = document.querySelector<HTMLElement>('#comments')!;
		if (this.list.count > 0) {
			root.classList.remove('no-comments');
		} else {
			root.classList.add('no-comments');
		}
	}

	locate(id: any) {
		let ui = new CommentNodeUI(id);
		ui.locate();
		history.replaceState(null, '', `#${ui.htmlID}`);
	}
	gen_comment_item(cmt: any) {
		// 把可能的 HTML 特殊字符转义以作为纯文本嵌入到页面中。
		// 单、双引号均没必要转换，任何时候都不会引起歧义。
		const h2t = (h: any) => {
			const map = {'&': '&amp;', '<': '&lt;', '>': '&gt;'};
			return h.replace(/[&<>]/g, (c: any) => map[c as keyof typeof map]);
		};
		// 转义成属性值。
		// 两种情况：手写和非手写。
		// 手写的时候知道什么时候需要把值用单、双引号包起来，跟本函数无关。
		// 如果是构造 HTML，则（我）总是放在单、双引号中，所以 < > 其实没必要转义，
		// 而如果可能不放在引号中，则需要转义。' " 则总是需要转义。
		// 试了一下在火狐中执行 temp0.setAttribute('title', 'a > b')，不管是查看或者编辑，都没被转义。
		// https://mina86.com/2021/no-you-dont-need-to-escape-that/
		const h2a = (h: any) => {
			const map = {'&': '&amp;', "'": '&#39;', '"': '&quot;'};
			return h.replace(/[&'"]/g, (c: any) => map[c as keyof typeof map]);
		};

		let loggedin = cmt.ip != '';
		let date = new TimeWithZone(cmt.date, cmt.date_timezone);

		// 登录后可以显示评论者的详细信息
		let info = '';
		if (loggedin) {
			info = `编号：${cmt.id}
用户：${cmt.user_id}
邮箱：${cmt.email}
地址：${cmt.ip}
位置：${cmt.geo_location}
`;
		}

		let urlContent = '';
		if (typeof cmt.url == 'string' && cmt.url.length) {
			let url = cmt.url;
			if (!url.match(/^https?:\/\//i)) {
				url = `http://${url}`;
			}
			try {
				let parsed = new URL(url);
				urlContent = `<span class="home"><a rel="nofollow" target="_blank" href="${h2a(url)}">${h2t(parsed.origin)}</a></span>`;
			} catch (e: any) {
				console.log(e);
			}
		}

		const isAuthor = cmt.user_id == TaoBlog.posts[+TaoBlog.post_id].user_id;

		let html = `
<li style="display: none;" class="comment-li" id="comment-${cmt.id}">
	<div class="comment-avatar">
		<a href="#comment-${cmt.id}" onclick="comment.locate(${cmt.id});return false;">
			<img src="${this.api.avatarURLOf(cmt.avatar)}" width="48px" height="48px" title="${h2a(info)}" loading=lazy>
		</a>
	</div>
	<div class="comment-meta">
		<span class="nickname${isAuthor ? " author" : ""}">${h2t(cmt.author)}</span>
		${urlContent}
		<time class="date${cmt.date!=cmt.modified?' edited':''}" datetime="${date.toJSON()}" data-timezone="${date.zone}" data-unix="${date.time}">${cmt.date_fuzzy}</time>
	</div>
	${cmt.source_type === 'markdown'
				? `<div class="comment-content html-content reset-list-style-type">${cmt.content}</div>`
				: `<div class="comment-content reset-list-style-type">${h2t(cmt.content)}</div>`}
	<div class="toolbar no-sel">
		<a class="reply-comment" aria-expanded="false" aria-controls="comment-form-div" onclick="comment.toggle_reply(${cmt.id});return false;">回复</a>
		<a class="edit-comment ${cmt.can_edit ? 'can-edit' : ''}" aria-expanded="false" aria-controls="comment-form-div" onclick="comment.edit(${cmt.id});return false;">编辑</a>
		<a class="delete-comment" onclick="confirm('确定要删除？') && comment.delete_me(${cmt.id});">删除</a>
	</div>
	<ol class="comment-replies" id="comment-reply-${cmt.id}"></ol>
</li>
`;

		return html;
	}
	toggle_reply(id: any) {
		const link = id > 0
			? document.querySelector<HTMLElement>(`#comment-${id} > .toolbar .reply-comment`)!
			: document.querySelector<HTMLElement>('#comments .post-comment')!;
		if (link.getAttribute('aria-expanded') === 'true') {
			this.hide();
		} else {
			this.reply_to(id);
		}
	}
	reply_to(p: any) {
		if (this.being_edited > 0) {
			this.being_edited = -1;
			this.form.popContent();
		}
		this.being_replied = +p;
		this.preview.show(false);
		this.showCommentBox(true, () => this.focus(), {
			allowEditingInfo: true,
		});
	}
	edit(c: any) {
		const link = document.querySelector<HTMLElement>(`#comment-${c} > .toolbar .edit-comment`)!;
		if (link.getAttribute('aria-expanded') === 'true') {
			this.hide();
			return;
		}
		if (this.being_replied > -1) {
			this.being_replied = -1;
			this.form.stashContent();
		}
		this.being_edited = c;
		this.preview.show(false);
		this.showCommentBox(true, ()=>this.focus(), {
			allowEditingInfo: false,
		});
	}
	focus() {
		this.form.elemSource.focus({ preventScroll: true });
		this.scheduleEditorScroll();
	}
	scheduleEditorScroll() {
		cancelAnimationFrame(this._editorScrollFrame);
		this._editorScrollFrame = requestAnimationFrame(() => this.ensureEditorVisible());
	}
	ensureEditorVisible() {
		const box = (document.getElementById('comment-form-div') as HTMLElement);
		const active = document.activeElement;
		if (!box.contains(active) || !(active)!.matches('textarea, input')) return;
		if (!(active)!.getClientRects().length) return;

		const top = (window.visualViewport?.offsetTop ?? 0) + 12;
		// 编辑正文时尽量把整个编辑框顶到可视区域顶部，给键盘留足空间。
		// 编辑用户信息时对齐当前输入项，避免它仍被键盘挡住。
		const target = active === this.form.elemSource ? box : active;
		const delta = (target)!.getBoundingClientRect().top - top;
		if (Math.abs(delta) >= 1) window.scrollBy({ top: delta, behavior: 'instant' });
	}
	async delete_me(id: any) {
		try {
			await this.api.deleteComment(id);
			const box = (document.getElementById('comment-form-div') as HTMLElement);
			if ((document.getElementById(`comment-${id}`) as HTMLElement).contains(box)) {
				this.hide();
				(document.getElementById('comment-list') as HTMLElement).before(box);
			}
			this.list.remove(id);
			this.toggle_post_comment_button();
		} catch (e: any) {
			alert(e);
		}
	}

	formData(): Record<string, any> {
		return {
			post_id: this.post_id,
			source_type: 'markdown',
			parent: this.being_replied, // 更新时没用这个字段
			...(TaoBlog.getUserID() > 0 ? {} : {
				author: this.form.author,
				email: this.form.email,
			}),
			url: this.form.url,
			source: this.form.source,
		};
	}
	async updateComment() {
		let { source } = this.formData();
		let id = this.being_edited;
		let raw = this.list.comments[id];

		let updated = await this.api.updateComment(id, new TimeWithZone(raw.modified), source);
		this.list.update(updated);

		this.clearContent();
		this.hide();
		this.preview.show(false);

		return updated;
	}
	setStates(states: any) {
		let submitButton = document.querySelector<HTMLInputElement>('#comment-submit')!;

		if (states.submitting) {
			submitButton.setAttribute('disabled', 'disabled');
			submitButton.value = '提交中...';
		}
		if (states.submitted) {
			submitButton.value = '发表';
			submitButton.removeAttribute('disabled');
		}
	}
	async createComment() {
		let body = this.formData();

		body.date_timezone = TimeWithZone.getTimezone();

		let cmt = await this.api.createComment(body);
		this.list.insert(cmt);
		this.toggle_post_comment_button();

		this.hide();
		this.clearContent();
		this.preview.show(false);
		if (TaoBlog.getUserID() <= 0) this.form.save();

		return cmt;
	}
	async showPreview() {
		let source = ((document.getElementById('comment-form') as HTMLFormElement).elements.namedItem('source') as HTMLInputElement).value;
		try {
			let rsp = await this.api.previewComment(+this.post_id, source);
			this.preview.setHTML(rsp.html);
		} catch (e: any) {
			this.preview.setError('预览失败：' + e);
		}
	}
	async login() {
		if (await TaoBlog.login()) this.updateLoginName();
	}
	async logout() {
		try {
			let path = `/admin/logout`;
			let rsp = await fetch(path, { method: 'POST'});
			if (!rsp.ok) { throw new Error(await rsp.text()); }
			document.body.classList.remove('signed-in');
		} catch (e: any) {
			alert('登出失败：' + e);
			return;
		}
	}
}

// 有些扩展脚本会同时处理评论内容中的数据，需要尽早（在 DOMContentLoaded 之前）完成。
// 在主题模板渲染函数里面被调用。
window.__initComments = () => {
	const articles = document.getElementsByTagName('article');
	// 只在单篇文章页显示的时候启用评论功能。
	if(articles.length != 1) {
		return;
	}

	const article = articles[0];
	article.insertAdjacentHTML('beforeend', commentHTML);

	let comment = new CommentManager(TaoBlog.post_id);
	window.comment = comment; // 全局变量，供 HTML 事件处理器使用
	comment.init();
};
