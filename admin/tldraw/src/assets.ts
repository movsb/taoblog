import { getAssetUrls } from '@tldraw/assets/selfHosted';

// Resolve against the bundle URL so custom admin prefixes also work.
export function getLocalAssetUrls(scriptUrl: string) {
	return getAssetUrls({ baseUrl: new URL('./tldraw-assets/', scriptUrl).href });
}
