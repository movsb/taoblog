(() => {
	// 只在主文档注入；文章 iframe 保持原有布局。
	document.documentElement.classList.add('notebook-native');
	const fallback = document.createElement('style');
	fallback.textContent = `
		html.notebook-native:not(:has(body.notebook)) { box-sizing: border-box; padding-top: 37px; }
		html.notebook-native body.admin.editor.notebook #notes-sidebar > header { padding-left: 82px; }
		html.notebook-native body.admin.editor.notebook #notes-sidebar > header .notes-back { display: none; }
		html.notebook-native body.admin.editor.notebook #notes-sidebar h1 { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
		html.notebook-native body.admin.editor.notebook.notes-sidebar-collapsed #notes-tabbar { padding-left: 82px; }
	`;
	document.documentElement.append(fallback);

	let scheduled = false;
	function updateRegions() {
		scheduled = false;
		const rect = (element: any) => {
			const { x, y, width, height } = element.getBoundingClientRect();
			return { x, y, width, height };
		};
		const headers = [...document.querySelectorAll<HTMLElement>('#notes-sidebar > header, #notes-tabbar')];
		const regions = headers.filter((element: HTMLElement) => element.getClientRects().length).map(rect);
		if (!document.querySelector<HTMLElement>('body.notebook')!) { regions.push({ x: 0, y: 0, width: innerWidth, height: 37 }); }
		const exclusions = headers.flatMap((header: HTMLElement) => [...header.querySelectorAll<HTMLElement>('button, a, input, label, .notes-document-tab, #notes-article-toolbar')]).map(rect);
		window.webkit.messageHandlers.notebook.postMessage({ regions, exclusions });
	}
	function schedule() {
		if (!scheduled) { scheduled = true; requestAnimationFrame(updateRegions); }
	}
	addEventListener('DOMContentLoaded', () => {
		const title = document.querySelector<HTMLElement>('#notes-sidebar h1')!;
		if (title && window.TaoBlogNativeNotebookName) {
			title.textContent = window.TaoBlogNativeNotebookName;
			title.title = title.textContent;
		}
		new MutationObserver(schedule).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'hidden', 'style'] });
		new ResizeObserver(schedule).observe(document.documentElement);
		document.addEventListener('scroll', schedule, true);
		schedule();
	}, { once: true });
	addEventListener('resize', schedule);

	// 兼容尚未部署原生菜单接口的笔记本页面，关闭前也检查现有编辑器。
	window.TaoBlogNativeFlush = async () => {
		if (window.TaoBlogNotebook) { return await window.TaoBlogNotebook.flush(); }
		for (const frame of document.querySelectorAll<HTMLIFrameElement>('#notes-pane-contents > iframe')) {
			const editor = frame.contentWindow?.TaoBlog?.notebookEditor;
			if (!editor || !await editor.flushNotebook()) { return false; }
		}
		return true;
	};
})();
