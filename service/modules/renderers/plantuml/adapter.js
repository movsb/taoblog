// Adapter for @plantuml/mcp-js 0.2.4 (PlantUML 1.2026.10).
// The headless build eliminates the unused dark mapper. Restore its native
// darkSchemeTheme behavior: prefer the explicit dark color, otherwise keep it.
// Calls are serialized by Go until the render callback and event loop finish.
var console = { log() {}, info() {}, warn() {}, error() {} };
let plantumlDark = false;
nspkc_ColorMapper_$callClinit();
nspkc_ColorMapper_IDENTITY.$fromColorSimple = function(color) {
	return (plantumlDark && color.$dark0 !== null ? color.$dark0 : color).$color2;
};
globalThis.plantumlRender = function(source, dark, callback) {
	plantumlDark = dark;
	nsptjh_PlantUMLHeadless_renderSvg$exported$2(source, callback);
};
