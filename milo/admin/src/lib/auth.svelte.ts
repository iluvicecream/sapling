import { miloApi, type UserEntry } from '#lib/api.js';

class AuthStore {
	user = $state<UserEntry | null>(null);
	loading = $state(true);
	serverOffline = $state(false);

	async refresh() {
		this.loading = true;
		try {
			const res = await miloApi.me();
			this.user = res.user;
			this.serverOffline = false;
		} catch {
			this.user = null;
			this.serverOffline = true;
		} finally {
			this.loading = false;
		}
	}

	async login(username: string, password: string) {
		const res = await miloApi.login(username, password);
		this.user = res.user;
		this.serverOffline = false;
	}

	async resetCredentials(newUsername: string, newPassword: string) {
		const res = await miloApi.resetCredentials(newUsername, newPassword);
		this.user = res.user;
	}

	async logout() {
		try {
			await miloApi.logout();
		} finally {
			this.user = null;
		}
	}
}

export const authState = new AuthStore();
