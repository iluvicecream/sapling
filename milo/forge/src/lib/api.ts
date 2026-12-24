export interface AuthUser {
	username: string;
	role: 'admin' | 'user';
	identity: string;
	must_reset_password?: boolean;
}

export interface MintedCertResponse {
	username: string;
	subject: string;
	expires_at: string;
	cert_pem: string;
	key_pem: string;
	ca_pem: string;
	sapling_config: string;
}

export interface TreeEntry {
	name: string;
	type: 'file' | 'tree';
	size?: number;
	id?: string;
}

export interface BookmarkEntry {
	name: string;
	commit: string;
}

export interface CommitEntry {
	id: string;
	author: string;
	date: string;
	message: string;
	parents: string[];
}

export type FilePreview =
	| { kind: 'text'; content: string; size: number }
	| { kind: 'binary'; size: number | null; label: string }
	| { kind: 'too_large'; size: number | null };

const MAX_PREVIEW_BYTES = 512 * 1024; // 512 KB

function detectBinary(bytes: Uint8Array): string | null {
	if (bytes.length === 0) return null;
	const b0 = bytes[0];
	const b1 = bytes[1];
	const b2 = bytes[2];
	const b3 = bytes[3];

	if (bytes.length >= 4) {
		// Mach-O (32/64-bit, big/little endian, universal)
		if (
			(b0 === 0xcf && b1 === 0xfa && b2 === 0xed && b3 === 0xfe) ||
			(b0 === 0xce && b1 === 0xfa && b2 === 0xed && b3 === 0xfe) ||
			(b0 === 0xfe && b1 === 0xed && b2 === 0xfa && b3 === 0xcf) ||
			(b0 === 0xfe && b1 === 0xed && b2 === 0xfa && b3 === 0xce) ||
			(b0 === 0xca && b1 === 0xfe && b2 === 0xba && b3 === 0xbe)
		) {
			return 'Mach-O executable';
		}
		// ELF
		if (b0 === 0x7f && b1 === 0x45 && b2 === 0x4c && b3 === 0x46) {
			return 'ELF executable';
		}
		// WebAssembly
		if (b0 === 0x00 && b1 === 0x61 && b2 === 0x73 && b3 === 0x6d) {
			return 'WebAssembly binary';
		}
		// Images
		if (
			(b0 === 0x89 && b1 === 0x50 && b2 === 0x4e && b3 === 0x47) ||
			(b0 === 0xff && b1 === 0xd8 && b2 === 0xff) ||
			(b0 === 0x47 && b1 === 0x49 && b2 === 0x46 && b3 === 0x38)
		) {
			return 'Image file';
		}
		// PDF
		if (b0 === 0x25 && b1 === 0x50 && b2 === 0x44 && b3 === 0x46) {
			return 'PDF document';
		}
		// Archives (ZIP, GZIP, ZSTD)
		if (
			(b0 === 0x50 && b1 === 0x4b && b2 === 0x03 && b3 === 0x04) ||
			(b0 === 0x1f && b1 === 0x8b) ||
			(b0 === 0x28 && b1 === 0xb5 && b2 === 0x2f && b3 === 0xfd)
		) {
			return 'Archive file';
		}
	}

	const sampleLen = Math.min(bytes.length, 8192);
	let suspicious = 0;
	for (let i = 0; i < sampleLen; i++) {
		const b = bytes[i];
		if (b === 0x00) {
			if (b0 === 0x4d && b1 === 0x5a) return 'Windows executable';
			return 'Binary file';
		}
		if (b < 0x09 || (b >= 0x0e && b <= 0x1f)) {
			suspicious++;
		}
	}
	if (sampleLen > 0 && suspicious / sampleLen > 0.3) {
		return 'Binary file';
	}
	return null;
}

const DEFAULT_API_BASE = 'http://127.0.0.1:8080';
const STORAGE_KEY = 'milo_api_base';

export function getApiBase(): string {
	if (typeof window !== 'undefined') {
		const saved = window.localStorage.getItem(STORAGE_KEY);
		if (saved) return saved.replace(/\/+$/, '');
	}
	return DEFAULT_API_BASE;
}

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(`${getApiBase()}${path}`, {
		...init,
		credentials: 'include',
		headers: {
			'Content-Type': 'application/json',
			...(init?.headers ?? {})
		}
	});
	const text = await res.text();
	let parsed: unknown;
	try {
		parsed = text ? JSON.parse(text) : {};
	} catch {
		parsed = { error: text };
	}
	if (!res.ok) {
		const msg =
			typeof parsed === 'object' && parsed !== null && 'error' in parsed
				? String((parsed as { error: unknown }).error)
				: `HTTP ${res.status}`;
		throw new Error(msg);
	}
	return parsed as T;
}

async function requestText(path: string): Promise<string> {
	const res = await fetch(`${getApiBase()}${path}`, { credentials: 'include' });
	const text = await res.text();
	if (!res.ok) {
		try {
			const parsed = JSON.parse(text) as { error?: string };
			throw new Error(parsed.error || `HTTP ${res.status}`);
		} catch (e) {
			if (e instanceof Error && e.message) throw e;
			throw new Error(text || `HTTP ${res.status}`);
		}
	}
	return text;
}

function buildRevQuery(params: { bookmark?: string; commit?: string; path?: string; limit?: number }): string {
	const q = new URLSearchParams();
	if (params.commit) q.set('commit', params.commit);
	else if (params.bookmark) q.set('bookmark', params.bookmark);
	if (params.path) q.set('path', params.path);
	if (params.limit) q.set('limit', String(params.limit));
	const s = q.toString();
	return s ? `?${s}` : '';
}

function pickCommitId(ids: unknown): string {
	if (typeof ids === 'string') return ids;
	if (ids && typeof ids === 'object') {
		const m = ids as Record<string, unknown>;
		for (const key of ['hg', 'git', 'bonsai']) {
			if (typeof m[key] === 'string' && m[key]) return m[key] as string;
		}
		for (const v of Object.values(m)) {
			if (typeof v === 'string' && v) return v;
		}
	}
	return '';
}

export const forgeApi = {
	me: () => requestJSON<{ user: AuthUser | null }>('/api/auth/me'),
	login: (username: string, password: string) =>
		requestJSON<{ user: AuthUser }>('/api/auth/login', {
			method: 'POST',
			body: JSON.stringify({ username, password })
		}),
	logout: () => requestJSON<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
	mintCert: (body: { username?: string; password?: string; ttl_days?: number }) =>
		requestJSON<MintedCertResponse>('/api/auth/mint-cert', {
			method: 'POST',
			body: JSON.stringify(body)
		}),

	async listRepos(): Promise<string[]> {
		const raw = await requestJSON<{ repos?: string[] } | string[]>('/api/forge/repos');
		if (Array.isArray(raw)) return raw;
		return raw.repos ?? [];
	},

	async listBookmarks(repo: string): Promise<BookmarkEntry[]> {
		const raw = await requestJSON<unknown>(
			`/api/forge/repos/${encodeURIComponent(repo)}/bookmarks`
		);
		const out: BookmarkEntry[] = [];
		const items: unknown[] = Array.isArray(raw)
			? raw
			: raw && typeof raw === 'object' && ('name' in raw || 'bookmark' in raw)
				? [raw]
				: [];

		if (items.length > 0) {
			for (const item of items) {
				if (!item || typeof item !== 'object') continue;
				const m = item as Record<string, unknown>;
				const name = String(m.bookmark ?? m.name ?? '');
				const commit = pickCommitId(m.ids ?? m.commit ?? m.id);
				if (name) out.push({ name, commit });
			}
		} else if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
			for (const [name, val] of Object.entries(raw as Record<string, unknown>)) {
				out.push({ name, commit: pickCommitId(val) });
			}
		}
		return out.sort((a, b) => a.name.localeCompare(b.name));
	},

	async listFiles(
		repo: string,
		opts: { bookmark?: string; commit?: string }
	): Promise<string[]> {
		const raw = await requestJSON<unknown>(
			`/api/forge/repos/${encodeURIComponent(repo)}/files${buildRevQuery(opts)}`
		);
		if (Array.isArray(raw)) {
			// scsc find-files --json may return ["a", "b"] or [["a", "b"]]
			const flat: string[] = [];
			for (const item of raw) {
				if (typeof item === 'string') flat.push(item);
				else if (Array.isArray(item)) {
					for (const sub of item) {
						if (typeof sub === 'string') flat.push(sub);
					}
				}
			}
			return flat;
		}
		return [];
	},

	async listTree(
		repo: string,
		opts: { bookmark?: string; commit?: string; path?: string }
	): Promise<TreeEntry[]> {
		const raw = await requestJSON<unknown>(
			`/api/forge/repos/${encodeURIComponent(repo)}/tree${buildRevQuery(opts)}`
		);
		const items: unknown[] = Array.isArray(raw)
			? raw
			: raw && typeof raw === 'object' && 'entries' in raw && Array.isArray((raw as { entries: unknown[] }).entries)
				? (raw as { entries: unknown[] }).entries
				: raw && typeof raw === 'object' && 'name' in raw
					? [raw]
					: [];

		const out: TreeEntry[] = [];
		for (const item of items) {
			if (typeof item === 'string') {
				out.push({ name: item, type: 'file' });
				continue;
			}
			if (item && typeof item === 'object') {
				const m = item as Record<string, unknown>;
				const name = String(m.name ?? '');
				if (!name) continue;
				const rawType = String(m.type ?? m.entry_type ?? 'file').toLowerCase();
				const isTree = rawType.includes('tree') || rawType.includes('dir');
				const size = typeof m.size === 'number' ? m.size : undefined;
				const id = typeof m.id === 'string' ? m.id : undefined;
				out.push({ name, type: isTree ? 'tree' : 'file', size, id });
			}
		}
		return out.sort((a, b) => {
			if (a.type !== b.type) return a.type === 'tree' ? -1 : 1;
			return a.name.localeCompare(b.name);
		});
	},

	getFileUrl(repo: string, opts: { bookmark?: string; commit?: string; path: string }): string {
		return `${getApiBase()}/api/forge/repos/${encodeURIComponent(repo)}/file${buildRevQuery(opts)}`;
	},

	getFile(repo: string, opts: { bookmark?: string; commit?: string; path: string }): Promise<string> {
		return requestText(`/api/forge/repos/${encodeURIComponent(repo)}/file${buildRevQuery(opts)}`);
	},

	async getFilePreview(
		repo: string,
		opts: { bookmark?: string; commit?: string; path: string },
		signal?: AbortSignal
	): Promise<FilePreview> {
		const res = await fetch(this.getFileUrl(repo, opts), {
			credentials: 'include',
			signal
		});
		if (!res.ok) {
			const text = await res.text();
			try {
				const parsed = JSON.parse(text) as { error?: string };
				throw new Error(parsed.error || `HTTP ${res.status}`);
			} catch (e) {
				if (e instanceof Error && e.message) throw e;
				throw new Error(text || `HTTP ${res.status}`);
			}
		}

		const headerLen = res.headers.get('content-length');
		const contentLength = headerLen ? Number.parseInt(headerLen, 10) : null;
		const validLength = contentLength !== null && Number.isFinite(contentLength) ? contentLength : null;

		if (!res.body) {
			const buf = new Uint8Array(await res.arrayBuffer());
			const binaryLabel = detectBinary(buf);
			if (binaryLabel) return { kind: 'binary', size: buf.byteLength, label: binaryLabel };
			if (buf.byteLength > MAX_PREVIEW_BYTES) return { kind: 'too_large', size: buf.byteLength };
			return { kind: 'text', content: new TextDecoder('utf-8', { fatal: false }).decode(buf), size: buf.byteLength };
		}

		const reader = res.body.getReader();
		const chunks: Uint8Array[] = [];
		let total = 0;
		let checkedBinary = false;

		try {
			while (true) {
				const { done, value } = await reader.read();
				if (done) break;
				if (!value || value.byteLength === 0) continue;

				if (!checkedBinary) {
					checkedBinary = true;
					const binaryLabel = detectBinary(value);
					if (binaryLabel) {
						await reader.cancel();
						return { kind: 'binary', size: validLength, label: binaryLabel };
					}
					if (validLength !== null && validLength > MAX_PREVIEW_BYTES) {
						await reader.cancel();
						return { kind: 'too_large', size: validLength };
					}
				}

				total += value.byteLength;
				if (total > MAX_PREVIEW_BYTES) {
					await reader.cancel();
					return { kind: 'too_large', size: validLength };
				}
				chunks.push(value);
			}
		} catch (err) {
			await reader.cancel().catch(() => {});
			throw err;
		}

		const merged = new Uint8Array(total);
		let offset = 0;
		for (const c of chunks) {
			merged.set(c, offset);
			offset += c.byteLength;
		}

		const binaryLabel = detectBinary(merged);
		if (binaryLabel) {
			return { kind: 'binary', size: total, label: binaryLabel };
		}

		return {
			kind: 'text',
			content: new TextDecoder('utf-8', { fatal: false }).decode(merged),
			size: total
		};
	},

	async getLog(
		repo: string,
		opts: { bookmark?: string; commit?: string; path?: string; limit?: number }
	): Promise<CommitEntry[]> {
		const raw = await requestJSON<unknown>(
			`/api/forge/repos/${encodeURIComponent(repo)}/log${buildRevQuery({ limit: 30, ...opts })}`
		);
		const items: unknown[] = Array.isArray(raw) ? raw : raw ? [raw] : [];
		const out: CommitEntry[] = [];
		for (const item of items) {
			if (!item || typeof item !== 'object') continue;
			const m = item as Record<string, unknown>;
			const id = pickCommitId(m.ids ?? m.id);
			const author = String(m.author ?? '');
			const date = String(m.date ?? m.timestamp ?? '');
			const message = String(m.message ?? m.summary ?? '');
			const rawParents = Array.isArray(m.parents) ? m.parents : [];
			const parents = rawParents.map(pickCommitId).filter(Boolean);
			if (id || message) {
				out.push({ id, author, date, message, parents });
			}
		}
		return out;
	},

	async getCommit(repo: string, commit: string): Promise<CommitEntry> {
		const raw = await requestJSON<unknown>(
			`/api/forge/repos/${encodeURIComponent(repo)}/commit?commit=${encodeURIComponent(commit)}`
		);
		const m = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
		const id = pickCommitId(m.ids ?? m.id) || commit;
		const author = String(m.author ?? '');
		const date = String(m.date ?? m.timestamp ?? '');
		const message = String(m.message ?? m.summary ?? '');
		const rawParents = Array.isArray(m.parents) ? m.parents : [];
		const parents = rawParents.map(pickCommitId).filter(Boolean);
		return { id, author, date, message, parents };
	},

	getDiff(repo: string, commit: string): Promise<string> {
		return requestText(
			`/api/forge/repos/${encodeURIComponent(repo)}/diff?commit=${encodeURIComponent(commit)}`
		);
	}
};
