async function checkTaskListItems(id: any, isPost: any, modified: any, checks: any, unchecks: any) {
	let path = `/v3/${isPost?'posts':'comments'}/${id}/tasks:check`;
	let body = {
		modification_time: modified,
		checks: checks,
		unchecks: unchecks,
	};
	let rsp = await fetch(path, {
		method: 'PATCH',
		headers: {
			'Content-Type': 'application/json',
		},
		body: JSON.stringify(body),
	});
	if (!rsp.ok) {
		let exception = await rsp.text();
		try { exception = JSON.parse(exception); }
		catch {}
		throw exception;
	}
	return await rsp.json();
}

// 文章编号目前来自于两个地方：
// <article id="xxx">
// TaoBlog.post_id = 1;
document.addEventListener('DOMContentLoaded', function() {
	let taskLists = document.querySelectorAll<HTMLElement>('ul.task-list');
	taskLists.forEach((list: HTMLElement)=>{
		list.querySelectorAll<HTMLInputElement>('.task-list-item > input[type=checkbox], .task-list-item > p > input[type=checkbox]').forEach((e: HTMLInputElement) => e.disabled = false);
	});
	taskLists.forEach((list: HTMLElement) =>list.addEventListener('click', async (e: Event) => {
		let checkBox = (e.target as HTMLElement);
		if (checkBox.tagName != 'INPUT' || (checkBox as HTMLInputElement).type != 'checkbox') { return; }

		// 禁止父级任务列表响应事件。
		e.stopPropagation();
		// 没用，进入到 click 事件的时候已经状态改变了，只是没表现在界面上。
		// e.preventDefault();
		// 暂时取消 check，防止状态改变失败的时候界面上已经变化了。
		(checkBox as HTMLInputElement).checked = !(checkBox as HTMLInputElement).checked;

		let listItem = checkBox.parentElement;
		if ((listItem)!.tagName == 'P') listItem = (listItem)!.parentElement;
		if (!(listItem)!.classList.contains('task-list-item')) { return; }
		const position = parseInt((listItem)!.getAttribute('data-source-position')!);
		if (!position) { return; }

		// 可能是文章、可能是评论。
		// 但是肯定先到达评论外层，然后才会到达文章。
		let id = undefined;
		let isPost = false;

		let node = listItem;
		while (node) {
			if (node.tagName == 'ARTICLE') {
				id = parseInt((node.getAttribute('id'))!);
				if (!id) { id = TaoBlog.post_id; }
				isPost = true;
				break
			} else if (node.classList.contains('comment-li')) {
				id = parseInt((node.getAttribute('id'))!.split('-')[1]);
				isPost = false;
				break
			}
			node = node.parentElement;
		}
		if (!node) { return; } // 不应该。

		if (!id) {
			alert('没有找到对应的编号，不可操作任务。');
			return;
		}

		let willCheck = !(checkBox as HTMLInputElement).checked;

		if (!confirm(`确定${willCheck  ? "" : "取消"}完成任务？`)) {
			return;
		}

		let obj = isPost
			? TaoBlog.posts[id]
			: TaoBlog.comments.find((c: any) => c.id == id);
		if (!obj) {
			alert('意外错误。');
			return;
		}

		let checks: any[] = [], unchecks: any[] = [];
		willCheck ? checks.push(position) : unchecks.push(position);
		try {
			let updated = await checkTaskListItems(id, isPost, obj.modified, checks, unchecks);
			obj.modified = updated.modification_time;
			if (willCheck) {
				(listItem)!.classList.add('checked');
			} else {
				(listItem)!.classList.remove('checked');
			}
			(checkBox as HTMLInputElement).checked = !(checkBox as HTMLInputElement).checked;
		} catch(e: any) {
			alert('任务更新失败：' + (e.message ?? e));
		} finally {
		}
	}));
}, {once: true});
