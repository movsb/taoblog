import { PostFormUI } from './post-form.mjs';

document.addEventListener('DOMContentLoaded', () => {
	const post = TaoBlog.posts[TaoBlog.post_id];
	const form = new PostFormUI();
	form.initFrom(post);
	form.showDraftRecovery(TaoBlog.postDraft);
	console.log('form', form);

	// 在捕获阶段处理，确保编辑区获得焦点时也能保存。
	document.addEventListener('keydown', async event => {
		if (event.isComposing || event.altKey || event.shiftKey ||
			!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 's') {
			return;
		}
		event.preventDefault();
		event.stopPropagation();
		await form.triggerSubmit();
	}, true);
}, {once: true});
