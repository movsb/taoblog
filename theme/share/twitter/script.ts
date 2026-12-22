document.addEventListener('DOMContentLoaded', () => {
	const action = document.querySelector<HTMLElement>('[data-twitter-action] [data-twitter-post-id]')!;
	const dialog = document.querySelector<HTMLDialogElement>('dialog[data-twitter-dialog]')!;
	if (!action || !dialog) return;
	const preview = dialog.querySelector<HTMLInputElement>('[data-twitter-preview]')!;
	const media = dialog.querySelector<HTMLElement>('[data-twitter-media]')!;
	const error = dialog.querySelector<HTMLElement>('[data-twitter-error]')!;
	const confirm = dialog.querySelector<HTMLButtonElement>('[data-twitter-confirm]')!;
	if (!preview || !media || !error || !confirm) return;
	const postID = action.dataset.twitterPostId;
	if (postID !== String(TaoBlog.post_id)) return;

	async function decode(rsp: any) {
		if (rsp.ok) return rsp.json();
		let message = await rsp.text();
		try { message = JSON.parse(message).message ?? message; } catch (_: any) {}
		throw new Error(message);
	}

	action.addEventListener('click', async (event: Event) => {
		event.preventDefault();
		error.textContent = '';
		preview.value = '正在生成预览…';
		media.replaceChildren();
		confirm.disabled = true;
		dialog.showModal();
		try {
			const data = await decode(await fetch(`/v3/posts/${postID}:previewForTwitter`));
			preview.value = data.text ?? '';
			for (const src of data.media_urls ?? []) {
				const element = /\.(mp4|mov|webm)$/i.test(src)
					? document.createElement('video')
					: document.createElement('img');
				element.src = src;
				if (element.tagName === 'VIDEO') (element as HTMLVideoElement).controls = true;
				media.append(element);
			}
			confirm.disabled = false;
		} catch (e: any) {
			preview.value = '';
			error.textContent = e.message;
		}
	});

	confirm.addEventListener('click', async () => {
		confirm.disabled = true;
		error.textContent = '';
		try {
			const data = await decode(await fetch(`/v3/posts/${postID}:publishToTwitter`, {
				method: 'POST',
				headers: {'Content-Type': 'application/json'},
				body: JSON.stringify({id: Number(postID)}),
			}));
			const link = document.createElement('a');
			link.href = data.url;
			link.target = '_blank';
			link.className = 'no-external';
			link.textContent = '推特';
			action.closest<HTMLElement>('[data-twitter-action]')!.replaceChildren(link);
			dialog.close();
		} catch (e: any) {
			error.textContent = e.message;
			confirm.disabled = false;
		}
	});
}, {once: true});
