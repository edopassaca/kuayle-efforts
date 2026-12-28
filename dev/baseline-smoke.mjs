import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createWriteStream } from 'node:fs';
import { mkdir } from 'node:fs/promises';
import { createRequire } from 'node:module';
import net from 'node:net';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';

const root = fileURLToPath(new URL('../', import.meta.url));
const require = createRequire(new URL('../UI/package.json', import.meta.url));
const { chromium, request, expect } = require('@playwright/test');
const output = path.join(root, 'tmp/effort-baseline-current');
const frontend = 'http://127.0.0.1:4174';
const backend = 'http://127.0.0.1:8080';
const children = [];
const logs = [];
const clients = [];
let browser;

for (const name of ['DATABASE_URL', 'REDIS_URL', 'BASELINE_CHROMIUM_PATH']) {
	assert.ok(process.env[name], `${name} must be set; use only the disposable baseline environment`);
}
assert.equal(process.env.BASELINE_DISPOSABLE, '1', 'Confirm the synthetic database with BASELINE_DISPOSABLE=1');

async function assertFree(port) {
	const socket = net.createServer();
	socket.listen(port, '127.0.0.1');
	await once(socket, 'listening');
	await new Promise((resolve, reject) => socket.close((error) => error ? reject(error) : resolve()));
}

function start(command, args, cwd, env, name) {
	const log = createWriteStream(path.join(output, `${name}.log`));
	logs.push(log);
	const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] });
	child.stdout.pipe(log, { end: false });
	child.stderr.pipe(log, { end: false });
	child.on('error', (error) => { child.startError = error; });
	children.push(child);
	return child;
}

async function waitReady(child, url) {
	const deadline = Date.now() + 60_000;
	while (Date.now() < deadline) {
		if (child.startError) throw child.startError;
		assert.equal(child.exitCode, null, `Process exited before ${url}; inspect ${output}`);
		assert.equal(child.signalCode, null, `Process stopped before ${url}; inspect ${output}`);
		let response;
		try {
			response = await fetch(url, { signal: AbortSignal.timeout(1000) });
		} catch (error) {
			if (!['ECONNREFUSED', 'UND_ERR_SOCKET'].includes(error.cause?.code) && error.name !== 'TimeoutError') {
				throw error;
			}
		}
		if (response) {
			assert.equal(response.status, 200, `${url} readiness status`);
			await response.arrayBuffer();
			return;
		}
		await delay(200);
	}
	throw new Error(`Timed out waiting for ${url}; inspect ${output}`);
}

async function status(client, method, route, expected, data) {
	const response = await client.fetch(route, { method, data, timeout: 15_000 });
	assert.equal(response.status(), expected, `${method} ${route}: expected ${expected}, got ${response.status()}`);
	console.log(`${method} ${route.replace(/baseline-[a-f0-9-]+/, 'baseline-fixture')} -> ${expected}`);
	return response;
}

try {
	await mkdir(output, { recursive: true });
	await assertFree(8080);
	await assertFree(4174);
	const api = start(path.join(output, 'server'), [], path.join(root, 'BE'), {
		PATH: process.env.PATH,
		DATABASE_URL: process.env.DATABASE_URL,
		REDIS_URL: process.env.REDIS_URL,
		JWT_SECRET: randomUUID() + randomUUID(),
		ENVIRONMENT: 'development',
		PORT: '8080',
		FRONTEND_URL: frontend,
		PUBLIC_DEMO_MODE: 'false',
		DEV_MACHINES_ENABLED: 'false',
		STORAGE_LOCAL_DIR: path.join(output, 'uploads'),
		BACKUP_DIR: path.join(output, 'backups')
	}, 'backend-smoke');
	await waitReady(api, `${backend}/ready`);
	const ui = start(process.execPath, [
		path.join(root, 'UI/node_modules/vite/bin/vite.js'),
		'preview', '--host', '127.0.0.1', '--port', '4174', '--strictPort'
	], path.join(root, 'UI'), { ...process.env, PUBLIC_DEMO_MODE: 'false' }, 'frontend-smoke');
	await waitReady(ui, `${frontend}/login`);

	const owner = await request.newContext({ baseURL: backend });
	const outsider = await request.newContext({ baseURL: backend });
	clients.push(owner, outsider);
	await status(outsider, 'GET', '/api/auth/me', 401);
	const password = `Baseline-${randomUUID()}-9!`;
	const email = `${randomUUID()}@baseline.test.invalid`;
	await status(owner, 'POST', '/api/auth/register', 201, { name: 'Baseline Owner', email, password });
	await status(owner, 'GET', '/api/auth/me', 200);
	const slug = `baseline-${randomUUID()}`;
	await status(owner, 'POST', '/api/workspaces', 201, { name: 'Synthetic baseline', slug });
	await status(owner, 'GET', `/api/workspaces/${slug}`, 200);
	await status(outsider, 'POST', '/api/auth/register', 201, {
		name: 'Baseline Outsider', email: `${randomUUID()}@baseline.test.invalid`, password
	});
	await status(outsider, 'GET', `/api/workspaces/${slug}`, 403);
	await status(outsider, 'PATCH', `/api/workspaces/${slug}`, 403, { name: 'Forbidden mutation' });
	const unchanged = await (await status(owner, 'GET', `/api/workspaces/${slug}`, 200)).json();
	assert.equal(unchanged.name, 'Synthetic baseline');

	browser = await chromium.launch({
		executablePath: process.env.BASELINE_CHROMIUM_PATH,
		headless: true,
		args: ['--disable-dev-shm-usage']
	});
	console.log(`Chromium ${browser.version()}`);
	const context = await browser.newContext({ locale: 'en-US' });
	await context.route('**/*', (route) =>
		new URL(route.request().url()).origin === frontend ? route.continue() : route.abort()
	);
	const page = await context.newPage();
	const pageErrors = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await page.goto(`${frontend}/login`);
	await expect(page.getByLabel('Email', { exact: true })).toBeVisible();
	await page.locator('#email').fill(email);
	await page.locator('#password').fill(password);
	const login = page.waitForResponse((response) =>
		new URL(response.url()).pathname === '/api/auth/login' && response.request().method() === 'POST'
	);
	await page.locator('form button[type="submit"]').first().click();
	assert.equal((await login).status(), 200);
	await expect(page).toHaveURL(`${frontend}/${slug}/inbox`);
	await expect(page.getByRole('main')).toBeVisible();
	await page.screenshot({ path: path.join(output, 'browser-smoke.png'), fullPage: true });
	assert.deepEqual(pageErrors, [], 'No browser runtime errors during the existing login/inbox flow');
	console.log('Real browser login -> workspace inbox: PASS; screenshot saved locally');
	console.log('BASELINE_SMOKE_PASS');
} finally {
	const cleanup = await Promise.allSettled([
		browser?.close(),
		...clients.map((client) => client.dispose())
	]);
	for (const child of children.reverse()) {
		if (!child.pid || child.exitCode !== null || child.signalCode !== null) continue;
		const exited = once(child, 'exit');
		child.kill('SIGTERM');
		const timedOut = await Promise.race([
			exited.then(() => false),
			delay(10_000, undefined, { ref: false }).then(() => true)
		]);
		if (timedOut) {
			child.kill('SIGKILL');
			await exited;
		}
	}
	for (const log of logs) log.end();
	const failures = cleanup.filter((result) => result.status === 'rejected');
	if (failures.length) {
		throw new AggregateError(failures.map((result) => result.reason), 'Smoke client cleanup failed');
	}
}
