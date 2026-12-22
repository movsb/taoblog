import { PostFormUI } from './post-form.ts';
import { initNotebook, softenNotebookIcons } from './notes.ts';

document.addEventListener('DOMContentLoaded', () => {
	if (TaoBlog.notebook && !TaoBlog.notebookPane) { initNotebook(); return; }
	if (TaoBlog.notebook) { softenNotebookIcons(); }
	const post = TaoBlog.posts[TaoBlog.post_id];
	const form = new PostFormUI();
	form.initFrom(post);
	if (TaoBlog.notebook) { TaoBlog.notebookEditor = form; }
	else { form.showDraftRecovery(TaoBlog.postDraft); }
	console.log('form', form);

	// 在捕获阶段处理，确保编辑区获得焦点时也能保存。
	document.addEventListener('keydown', async (event: KeyboardEvent) => {
		if (event.isComposing || event.altKey || event.shiftKey ||
			!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 's') {
			return;
		}
		event.preventDefault();
		event.stopPropagation();
		if (TaoBlog.notebook) { await form.flushNotebook(); }
		else { await form.triggerSubmit(); }
	}, true);
}, {once: true});
