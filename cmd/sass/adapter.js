var Sass = globalThis._cliPkgExports.pop();
Sass.load({immutable: Immutable});

function compileSass(source, filename, style, charset, quiet) {
	return Sass.compileString(source, {
		url: new URL(filename),
		syntax: filename.endsWith('.sass') ? 'indented' : 'scss',
		style,
		charset,
		logger: quiet ? Sass.Logger.silent : {
			warn(message) { sassWarn(message); },
			debug(message) { sassWarn(message); }
		},
		importers: [{
			canonicalize(url, context) {
				const resolved = sassResolve(url, context.containingUrl ? context.containingUrl.href : filename, context.fromImport);
				return resolved ? new URL(resolved) : null;
			},
			load(url) {
				return {
					contents: sassRead(url.href),
					syntax: url.pathname.endsWith('.sass') ? 'indented' : url.pathname.endsWith('.css') ? 'css' : 'scss'
				};
			}
		}]
	}).css;
}
