export type ServiceState = 'stopped' | 'starting' | 'running' | 'failed';

export interface ServiceStatus {
	name: string;
	enabled: boolean;
	state: ServiceState;
	pid?: number;
	address?: string;
	command?: string;
	started_at?: string;
	stopped_at?: string;
	last_exit_code?: number;
	last_error?: string;
}

export interface LogEntry {
	timestamp: string;
	stream: 'stdout' | 'stderr' | 'system';
	line: string;
}

export type RepoVisibility = 'private' | 'public';

export interface RepoACL {
	readers?: string[];
	writers?: string[];
}

export interface RepoEntry {
	id: number;
	name: string;
	description?: string;
	enabled: boolean;
	readonly: boolean;
	visibility?: RepoVisibility;
	acl?: RepoACL;
	default_commit_identity_scheme?: string;
}

export interface UserEntry {
	username: string;
	role: 'admin' | 'user';
	identity: string;
	must_reset_password?: boolean;
	created_at?: string;
}

export interface MintedCertResponse {
	username: string;
	subject: string;
	expires_at: string;
	cert_pem: string;
	key_pem: string;
	ca_pem: string;
	sapling_config: string;
	git_config?: string;
}

export interface MiloConfig {
	listen_addr: string;
	data_dir: string;
	deployment_name: string;
	binaries: {
		mononoke: string;
		scs_server: string;
		scsc: string;
		git_server?: string;
		lfs_server?: string;
	};
	services: {
		slapi: {
			enabled: boolean;
			host: string;
			port: number;
			readonly: boolean;
			tls_cert?: string;
			tls_key?: string;
			tls_ca?: string;
		};
		scs: {
			enabled: boolean;
			host: string;
			port: number;
		};
		git: {
			enabled: boolean;
			host: string;
			port: number;
			readonly: boolean;
		};
		lfs: {
			enabled: boolean;
			host: string;
			port: number;
			readonly: boolean;
			max_upload_size?: number;
		};
		admin: {
			enabled: boolean;
			dir: string;
			port: number;
			command?: string;
		};
		forge: {
			enabled: boolean;
			dir: string;
			port: number;
			command?: string;
		};
	};
	repos: RepoEntry[];
}

export interface StatusResponse {
	listen_addr: string;
	data_dir: string;
	deployment_name: string;
	repo_count: number;
	services: ServiceStatus[];
}

export interface ServiceResourceUsage {
	name: string;
	cpu_percent: number;
	ram_bytes: number;
	processes: number;
}

export interface MetricsSample {
	timestamp: string;
	cpu_percent: number;
	cpu_cores: number;
	ram_used_bytes: number;
	ram_total_bytes: number;
	ram_percent: number;
	storage_used_bytes: number;
	storage_total_bytes: number;
	storage_percent: number;
	process_count: number;
	services?: ServiceResourceUsage[];
}

export interface MetricsSnapshot {
	current: MetricsSample;
	history: MetricsSample[];
}

const DEFAULT_API_BASE = '';
const STORAGE_KEY = 'milo_api_base';

export function getApiBase(): string {
	if (typeof window !== 'undefined') {
		const saved = window.localStorage.getItem(STORAGE_KEY);
		if (saved) return saved.replace(/\/+$/, '');
	}
	return DEFAULT_API_BASE;
}

export function setApiBase(url: string): void {
	if (typeof window !== 'undefined') {
		const cleaned = url.trim().replace(/\/+$/, '');
		if (cleaned) {
			window.localStorage.setItem(STORAGE_KEY, cleaned);
		} else {
			window.localStorage.removeItem(STORAGE_KEY);
		}
	}
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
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

export const miloApi = {
	getStatus: () => request<StatusResponse>('/api/status'),
	getMetrics: () => request<MetricsSnapshot>('/api/metrics'),
	getConfig: () => request<MiloConfig>('/api/config'),
	updateConfig: (cfg: MiloConfig) =>
		request<MiloConfig>('/api/config', { method: 'PUT', body: JSON.stringify(cfg) }),
	applyConfig: () =>
		request<{ applied: boolean; mononoke_config_dir: string; deployment_name: string }>(
			'/api/config/apply',
			{ method: 'POST' }
		),

	listRepos: () => request<{ repos: RepoEntry[] }>('/api/repos'),
	createRepo: (repo: {
		name: string;
		description?: string;
		readonly?: boolean;
		visibility?: RepoVisibility;
		acl?: RepoACL;
		default_commit_identity_scheme?: string;
	}) => request<RepoEntry>('/api/repos', { method: 'POST', body: JSON.stringify(repo) }),
	updateRepo: (
		name: string,
		patch: {
			description?: string;
			visibility?: RepoVisibility;
			readonly?: boolean;
			enabled?: boolean;
			acl?: RepoACL;
		}
	) =>
		request<RepoEntry>(`/api/repos/${encodeURIComponent(name)}`, {
			method: 'PATCH',
			body: JSON.stringify(patch)
		}),
	deleteRepo: (name: string) =>
		request<{ deleted: string }>(`/api/repos/${encodeURIComponent(name)}`, { method: 'DELETE' }),

	startService: (name: string) =>
		request<ServiceStatus>(`/api/services/${encodeURIComponent(name)}/start`, { method: 'POST' }),
	stopService: (name: string) =>
		request<ServiceStatus>(`/api/services/${encodeURIComponent(name)}/stop`, { method: 'POST' }),
	restartService: (name: string) =>
		request<ServiceStatus>(`/api/services/${encodeURIComponent(name)}/restart`, { method: 'POST' }),
	getServiceLogs: (name: string, limit = 200) =>
		request<{ service: string; logs: LogEntry[] }>(
			`/api/services/${encodeURIComponent(name)}/logs?limit=${limit}`
		),
	logStreamUrl: (name: string) =>
		`${getApiBase()}/api/services/${encodeURIComponent(name)}/logs/stream`,

	getLiveScsRepos: () => request<{ repos: string[] }>('/api/forge/repos'),

	listUsers: () => request<{ users: UserEntry[] }>('/api/users'),
	createUser: (user: { username: string; password: string; role: 'admin' | 'user' }) =>
		request<UserEntry>('/api/users', { method: 'POST', body: JSON.stringify(user) }),
	deleteUser: (username: string) =>
		request<{ deleted: string }>(`/api/users/${encodeURIComponent(username)}`, {
			method: 'DELETE'
		}),
	mintCert: (body: { username: string; password: string; ttl_days?: number }) =>
		request<MintedCertResponse>('/api/auth/mint-cert', {
			method: 'POST',
			body: JSON.stringify(body)
		}),

	me: () => request<{ user: UserEntry | null }>('/api/auth/me'),
	login: (username: string, password: string) =>
		request<{ user: UserEntry }>('/api/auth/login', {
			method: 'POST',
			body: JSON.stringify({ username, password })
		}),
	logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
	resetCredentials: (new_username: string, new_password: string) =>
		request<{ user: UserEntry }>('/api/auth/reset-credentials', {
			method: 'POST',
			body: JSON.stringify({ new_username, new_password })
		})
};
