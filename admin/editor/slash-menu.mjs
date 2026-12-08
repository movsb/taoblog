// Only offer commands at the start of an otherwise empty Markdown line.
export function slashContext(source, offset) {
	if (offset <= 0 || offset > source.length) { return null; }
	const start = source.lastIndexOf('\n', offset - 1) + 1;
	const end = source.indexOf('\n', offset);
	const prefix = source.slice(start, offset);
	const match = /^(\s*)\/([^\s/]*)$/.exec(prefix);
	if (!match || source.slice(offset, end < 0 ? source.length : end).trim()) { return null; }
	return { start: start + match[1].length, end: offset, query: match[2].toLowerCase() };
}

function separator() {
	const date = new Date();
	const pad = value => String(value).padStart(2, '0');
	return `--- ${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())} ---\n\n`;
}

export class SlashMenu {
	constructor(container, editor, textarea) {
		this.container = container;
		this.editor = editor;
		this.textarea = textarea;
		this.menu = document.getElementById('slash-menu');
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
		container.addEventListener('keyup', event => {
			if (!['ArrowDown', 'ArrowUp', 'Enter', 'Escape'].includes(event.key)) { this.update(); }
		});
		container.addEventListener('keydown', event => this.keydown(event), true);
		container.addEventListener('pointerup', () => this.close());
		container.addEventListener('scroll', () => this.close(), true);
		window.addEventListener('resize', () => this.close());
		document.addEventListener('pointerdown', event => {
			if (!this.menu.contains(event.target) && !container.contains(event.target)) { this.close(); }
		});
		this.menu.addEventListener('pointerdown', event => event.preventDefault());
		this.input.addEventListener('blur', () => this.close());
	}

	selection() {
		if (!this.editor) {
			if (this.textarea.selectionStart !== this.textarea.selectionEnd) { return null; }
			return this.textarea.selectionStart;
		}
		const focus = this.editor.getSelection(false);
		const anchor = this.editor.getSelection(true);
		if (!focus || !anchor || focus.row !== anchor.row || focus.col !== anchor.col) { return null; }
		return this.textarea.value.split('\n').slice(0, focus.row).reduce((length, line) => length + line.length + 1, 0) + focus.col;
	}

	update() {
		if (this.composing) { return; }
		const offset = this.selection();
		const context = offset === null ? null : slashContext(this.textarea.value, offset);
		const commands = context ? this.commands.filter(command => command.keywords.includes(context.query)) : [];
		if (!commands.length) { this.close(); return; }
		this.context = context;
		this.visibleCommands = commands;
		this.index = 0;
		this.menu.replaceChildren();
		commands.forEach((command, index) => {
			const button = document.createElement('button');
			button.type = 'button';
			button.role = 'option';
			button.id = `slash-command-${index}`;
			button.textContent = `${command.icon}  ${command.name}`;
			button.addEventListener('click', () => this.insert(index));
			this.menu.appendChild(button);
		});
		this.input.setAttribute('aria-controls', this.menu.id);
		this.highlight();
		this.menu.showPopover();
		const selection = window.getSelection();
		const rect = this.editor && selection?.rangeCount ? selection.getRangeAt(0).getBoundingClientRect() : this.input.getBoundingClientRect();
		const fallback = this.input.getBoundingClientRect();
		const left = rect.width || rect.height ? rect.left : fallback.left + 16;
		const bottom = rect.width || rect.height ? rect.bottom : fallback.top + 40;
		this.menu.style.left = `${Math.max(8, Math.min(left, window.innerWidth - this.menu.offsetWidth - 8))}px`;
		this.menu.style.top = `${Math.max(8, Math.min(bottom + 8, window.innerHeight - this.menu.offsetHeight - 8))}px`;
	}

	highlight() {
		Array.from(this.menu.children).forEach((button, index) => button.setAttribute('aria-selected', String(index === this.index)));
		this.input.setAttribute('aria-activedescendant', this.menu.children[this.index].id);
	}

	keydown(event) {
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

	insert(index) {
		const context = this.context;
		if (!context || this.selection() !== context.end) { this.close(); return; }
		const value = this.visibleCommands[index].insert();
		this.close();
		this.input.focus();
		if (this.editor) {
			const position = offset => {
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
		this.context = null;
		this.menu.hidePopover();
		this.input.removeAttribute('aria-activedescendant');
		this.input.removeAttribute('aria-controls');
	}
}
