import type {
	BookmarkEntry,
	CommitEntry,
	FilePreview,
	ForgeEndpoints,
	ForgeRepoMeta
} from '#lib/api.js';

// Module-level stale-while-revalidate (SWR) cache shared across Forge routes so
// switching repos, tabs, bookmarks, files, or commit diffs renders instantaneously
// without blank flashes, while silently refreshing in the background.

interface DiffCacheEntry {
	commit: CommitEntry | null;
	patch: string;
}

class ForgeCache {
	endpoints: ForgeEndpoints | null = null;
	repoList: ForgeRepoMeta[] | null = null;
	repoMeta = new Map<string, ForgeRepoMeta>();
	bookmarks = new Map<string, BookmarkEntry[]>();
	selectedBookmark = new Map<string, string>();
	filePaths = new Map<string, string[]>(); // key: `${repo}:${bookmark}`
	lastFile = new Map<string, string>(); // key: `${repo}:${bookmark}`
	filePreview = new Map<string, FilePreview>(); // key: `${repo}:${bookmark}:${path}`
	commits = new Map<string, CommitEntry[]>(); // key: `${repo}:${bookmark}`
	diffs = new Map<string, DiffCacheEntry>(); // key: `${repo}:${commitId}`

	clear() {
		this.repoList = null;
		this.repoMeta.clear();
		this.bookmarks.clear();
		this.selectedBookmark.clear();
		this.filePaths.clear();
		this.lastFile.clear();
		this.filePreview.clear();
		this.commits.clear();
		this.diffs.clear();
	}
}

export const forgeCache = new ForgeCache();
