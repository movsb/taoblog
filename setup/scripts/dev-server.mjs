import { readdir, stat, mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';

// Poll only Go inputs, so generated editor bundles and runtime databases do not restart Go.
const ignored = new Set(['.git', '.tmp', '.vscode', 'node_modules', 'vendor']);
async function snapshot(directory = '.') {
	const files = [];
	for (const entry of await readdir(directory, { withFileTypes: true })) {
		const path = join(directory, entry.name);
		if (entry.isDirectory() && !ignored.has(entry.name)) {
			files.push(...await snapshot(path));
		} else if (entry.isFile() && (entry.name.endsWith('.go') || path === 'go.mod' || path === 'go.sum')) {
			const info = await stat(path);
			files.push(`${path}:${info.mtimeMs}:${info.size}`);
		}
	}
	return files.sort();
}

const directory = await mkdtemp(join(tmpdir(), 'taoblog-dev-'));
const binary = join(directory, 'server');
let stopping = false;
let builder;
let server;
async function stop(process) {
	if (!process || process.exitCode !== null) { return; }
	process.kill('SIGTERM');
	const timeout = setTimeout(() => process.kill('SIGKILL'), 5000);
	try {
		await process.exited;
	} finally {
		clearTimeout(timeout);
	}
}
function shutdown() {
	stopping = true;
	builder?.kill('SIGTERM');
	server?.kill('SIGTERM');
}
process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);

try {
	let previous;
	while (!stopping) {
		const current = JSON.stringify(await snapshot());
		if (current !== previous) {
			// Wait briefly for a save involving several files to finish.
			await Bun.sleep(300);
			previous = JSON.stringify(await snapshot());
			if (stopping) { break; }
			console.log('[dev] Go 源码变化，正在编译…');
			builder = Bun.spawn(['go', 'build', '-o', binary, 'main.go'], { stdin: 'inherit', stdout: 'inherit', stderr: 'inherit' });
			const result = await builder.exited;
			builder = undefined;
			if (stopping) { break; }
			if (result === 0) {
				await stop(server);
				if (stopping) { break; }
				console.log('[dev] 启动服务');
				server = Bun.spawn([binary, 'server', ...process.argv.slice(2)], { stdin: 'inherit', stdout: 'inherit', stderr: 'inherit' });
			} else {
				console.error('[dev] 编译失败，保留原服务；修改源码后重试。');
			}
		}
		await Bun.sleep(500);
	}
} finally {
	await stop(builder);
	await stop(server);
	await rm(directory, { recursive: true, force: true });
}
