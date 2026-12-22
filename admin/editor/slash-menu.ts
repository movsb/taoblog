// Only offer commands at the start of an otherwise empty Markdown line.
export function slashContext(source: any, offset: any) {
	if (offset <= 0 || offset > source.length) { return null; }
	const start = source.lastIndexOf('\n', offset - 1) + 1;
	const end = source.indexOf('\n', offset);
	const prefix = source.slice(start, offset);
	const match = /^(\s*)\/([^\s/]*)$/.exec(prefix);
	if (!match || source.slice(offset, end < 0 ? source.length : end).trim()) { return null; }
	return { start: start + match[1].length, end: offset, query: match[2].toLowerCase() };
}

export function menuPosition(caret: any, size: any, viewport: any) {
	const left = viewport.left + 8;
	const top = viewport.top + 8;
	const right = viewport.left + viewport.width - 8;
	const bottom = viewport.top + viewport.height - 8;
	const below = caret.bottom + 8;
	const above = caret.top - size.height - 8;
	return {
		left: Math.max(left, Math.min(caret.left, right - size.width)),
		top: Math.max(top, Math.min(below + size.height <= bottom ? below : above, bottom - size.height)),
	};
}

function separator() {
	const date = new Date();
	const pad = (value: any) => String(value).padStart(2, '0');
	return `--- ${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())} ---\n\n`;
}

export class SlashMenu {
	declare container: any;
	declare editor: any;
	declare textarea: any;
	declare menu: HTMLElement;
	declare input: any;
	declare commands: {
		name: string;
		keywords: string;
		icon: string;
		insert: () => string;
	}[];
	declare context: {
		source: any;
		start: any;
		end: any;
		query: string;
	} | null;
	declare index: number;
	declare composing: boolean;
	declare visibleCommands: {
		name: string;
		keywords: string;
		icon: string;
		insert: () => string;
	}[];
	declare _menuPointer: {
		id: any;
		x: any;
		y: any;
		valid: boolean;
		released: boolean;
	} | null;

	constructor(container: any, editor: any, textarea: any) {
		this.container = container;
		this.editor = editor;
		this.textarea = textarea;
		this.menu = (document.getElementById('slash-menu') as HTMLElement);
		this.input = editor?.e ?? textarea;
		this.commands = [
			{ name: '任务列表', keywords: 'task todo 任务列表', icon: '☑', insert: () => '- [ ] ' },
			{ name: '分隔线', keywords: 'separator divider 分隔线', icon: '—', insert: separator },
		];
		this.context = null;
		this.index = 0;
		this.composing = false;
		container.addEventListener('compositionstart', () => { this.composing = true; this.close(); });
		container.addEventListener('compositionend', () => { this.composing = false; queueMicrotask(() => this.update()); });
		container.addEventListener('input', () => queueMicrotask(() => this.update()));
		container.addEventListener('keyup', (event: any) => {
			if (!['ArrowDown', 'ArrowUp', 'Enter', 'Escape'].includes(event.key)) { this.update(); }
		});
		container.addEventListener('keydown', (event: any) => this.keydown(event), true);
		container.addEventListener('pointerup', () => this.close());
		container.addEventListener('scroll', () => this.position(), true);
		window.addEventListener('resize', () => this.position());
		window.addEventListener('scroll', () => this.position());
		window.visualViewport?.addEventListener('resize', () => this.position());
		window.visualViewport?.addEventListener('scroll', () => this.position());
		document.addEventListener('pointerdown', (event: PointerEvent) => {
			if (!this.menu.contains((event.target as HTMLElement)) && !container.contains((event.target as HTMLElement))) { this.close(); }
		});
		this.menu.addEventListener('pointerdown', (event: PointerEvent) => event.preventDefault());
		this.menu.addEventListener('contextmenu', (event: PointerEvent) => event.preventDefault());
		this.input.addEventListener('blur', () => {
			if (!this._menuPointer) { this.close(); }
		});
	}

	selection() {
		if (!this.editor) {
			if (this.textarea.selectionStart !== this.textarea.selectionEnd) { return null; }
			return this.textarea.selectionStart;
		}
		const focus = this.editor.getSelection(false);
		const anchor = this.editor.getSelection(true);
		if (!focus || !anchor || focus.row !== anchor.row || focus.col !== anchor.col) { return null; }
		return this.textarea.value.split('\n').slice(0, focus.row).reduce((length: any, line: any) => length + line.length + 1, 0) + focus.col;
	}

	update() {
		if (this.composing || this._menuPointer) { return; }
		const offset = this.selection();
		const context = offset === null ? null : slashContext(this.textarea.value, offset);
		const commands = context ? this.commands.filter((command: { name: string; keywords: string; icon: string; insert: () => string; }) => command.keywords.includes(context.query)) : [];
		if (!commands.length) { this.close(); return; }
		this.context = { ...context!, source: this.textarea.value };
		this.visibleCommands = commands;
		this.index = 0;
		this.menu.replaceChildren();
		commands.forEach((command: { name: string; keywords: string; icon: string; insert: () => string; }, index: number) => {
			const button = document.createElement('button');
			button.type = 'button';
			button.role = 'option';
			button.id = `slash-command-${index}`;
			button.textContent = `${command.icon}  ${command.name}`;
			this.bindCommand(button, index);
			this.menu.appendChild(button);
		});
		this.input.setAttribute('aria-controls', this.menu.id);
		this.highlight();
		this.menu.showPopover();
		this.position();
	}

	position() {
		if (!this.context || this._menuPointer) { return; }
		const viewport = window.visualViewport;
		const bounds = {
			left: viewport?.offsetLeft ?? 0,
			top: viewport?.offsetTop ?? 0,
			width: viewport?.width ?? window.innerWidth,
			height: viewport?.height ?? window.innerHeight,
		};
		this.menu.style.maxHeight = `${Math.max(0, bounds.height - 16)}px`;
		const selection = window.getSelection();
		const rect = this.editor && selection?.rangeCount ? selection.getRangeAt(0).getBoundingClientRect() : this.input.getBoundingClientRect();
		const fallback = this.input.getBoundingClientRect();
		const caret = rect.width || rect.height ? rect : { left: fallback.left + 16, top: fallback.top + 16, bottom: fallback.top + 40 };
		const position = menuPosition(caret, { width: this.menu.offsetWidth, height: this.menu.offsetHeight }, bounds);
		this.menu.style.left = `${position.left}px`;
		this.menu.style.top = `${position.top}px`;
	}

	bindCommand(button: any, index: any) {
		let gesture: any = null;
		button.addEventListener('pointerdown', (event: any) => {
			if (event.button !== 0 || !event.isPrimary) { return; }
			event.preventDefault();
			event.stopPropagation();
			gesture = { id: event.pointerId, x: event.clientX, y: event.clientY, valid: true, released: false };
			this._menuPointer = gesture;
			button.setPointerCapture(event.pointerId);
		});
		button.addEventListener('pointermove', (event: any) => {
			if (gesture?.id !== event.pointerId) { return; }
			if (Math.hypot(event.clientX - gesture.x, event.clientY - gesture.y) > 10) { gesture.valid = false; }
		});
		button.addEventListener('pointerup', (event: any) => {
			if (!gesture || gesture.id !== event.pointerId) { return; }
			event.stopPropagation();
			const rect = button.getBoundingClientRect();
			gesture.valid &&= event.clientX >= rect.left && event.clientX <= rect.right
				&& event.clientY >= rect.top && event.clientY <= rect.bottom
				&& Math.hypot(event.clientX - gesture.x, event.clientY - gesture.y) <= 10;
			gesture.released = true;
		});
		button.addEventListener('pointercancel', () => {
			gesture = null;
			this._menuPointer = null;
			this.close();
		});
		button.addEventListener('click', (event: any) => {
			// Keep the menu in place until the release-generated click is consumed.
			event.preventDefault();
			event.stopPropagation();
			const activate = gesture ? this._menuPointer === gesture && gesture.valid && gesture.released : event.detail === 0;
			gesture = null;
			this._menuPointer = null;
			if (activate) { this.insert(index, true); }
		});
	}

	highlight() {
		(Array.from(this.menu.children) as HTMLElement[]).forEach((button: HTMLElement, index: number) => button.setAttribute('aria-selected', String(index === this.index)));
		this.input.setAttribute('aria-activedescendant', this.menu.children[this.index].id);
	}

	keydown(event: any) {
		if (!this.context || event.isComposing || this.composing) { return; }
		if (['ArrowDown', 'ArrowUp', 'Enter', 'Escape', 'Tab'].includes(event.key)) {
			if (event.key === 'Tab') { this.close(); return; }
			event.preventDefault();
			event.stopImmediatePropagation();
			if (event.key === 'Escape') { this.close(); }
			else if (event.key === 'Enter') { this.insert(this.index); }
			else {
				this.index = (this.index + (event.key === 'ArrowDown' ? 1 : -1) + this.visibleCommands.length) % this.visibleCommands.length;
				this.highlight();
			}
		} else if (['ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown'].includes(event.key)) {
			this.close();
		}
	}

	insert(index: any, restoreSelection: boolean = false) {
		const context = this.context;
		if (!context || context.source !== this.textarea.value
			|| (!restoreSelection && this.selection() !== context.end)) {
			this.close();
			return;
		}
		const value = this.visibleCommands[index].insert();
		this.close();
		this.input.focus();
		if (this.editor) {
			const position = (offset: any) => {
				const lines = this.textarea.value.slice(0, offset).split('\n');
				return { row: lines.length - 1, col: lines.at(-1).length };
			};
			this.editor.paste(value, position(context.start), position(context.end));
		} else {
			this.textarea.setRangeText(value, context.start, context.end, 'end');
			this.textarea.dispatchEvent(new Event('input', { bubbles: true }));
		}
	}

	close() {
		this._menuPointer = null;
		this.context = null;
		this.menu.hidePopover();
		this.input.removeAttribute('aria-activedescendant');
		this.input.removeAttribute('aria-controls');
	}
}
