interface Window {
	TaoBlog: __TaoBlog;
	[key: string]: any;
}
interface Uint8ArrayConstructor {
	fromBase64(value: string): Uint8Array<ArrayBuffer>;
}
interface Uint8Array<TArrayBuffer extends ArrayBufferLike = ArrayBufferLike> {
	toBase64(): string;
}
interface HTMLElement {
	[key: `__${string}`]: any;
}
type NamedFormElements = HTMLFormControlsCollection & Record<string, HTMLInputElement>;
interface WebAuthnAPI {
	beginRegistration(): Promise<CredentialCreationOptions>;
	finishRegistration(options: unknown): Promise<void>;
}
interface WebAuthn {
	register(): Promise<void | null>;
}
interface HTMLElement {
	_tvz?: TimeWithZone;
	_tab?: import('../admin/editor/tabs.ts').Tab;
}
declare const Sortable: any;
declare namespace TinyMDE {
	class Editor {
		[key: string]: any;
		constructor(options: any);
	}
}
declare namespace JavaScriptTableEditor {
	class TableEditor {
		[key: string]: any;
		constructor(...args: any[]);
	}
}
declare function renderTldrawComponent(placeholder: HTMLElement, props: any): void;
declare function thumbHashToDataURL(hash: Uint8Array): string;
declare const abc2svg: any;
declare const ToAudio: any;
// These values are injected by the Go score renderer before executing render.js.
declare const fontFamily: string;
declare const fontURL: string;
declare const prefix: string;
declare const source: string;
declare const comment: CommentManager;
interface File {
	parentPath?: string;
}
interface HTMLLIElement {
	_valid?: boolean;
}
declare namespace JavaScriptTableEditor {
	class Table {
		[key: string]: any;
		constructor(...args: any[]);
	}
}
