import { createRoot } from 'react-dom/client'
import App, { type AppProps } from './App.tsx'

declare global {
	interface Window {
		renderTldrawComponent: (placeholder: HTMLElement, props: AppProps) => void;
	}
}

// 给纯 JS 使用的渲染函数
window.renderTldrawComponent = function (placeholder: HTMLElement, props: AppProps) {
	const root = createRoot(placeholder);
	root.render(<App {...props} />);
};
