import { computed, signal } from '@angular/core';
import type {
  Commit,
  GitFlowSuggestion,
  GraphNode,
  References,
  Remote,
  Stash,
  WorkingCopy,
  Worktree,
} from '@backend/domain';
import { Service as DiffsService } from '@backend/features/diffs';
import { Service as GitFlowService } from '@backend/features/gitflow';
import { Service as HistoryService } from '@backend/features/history';
import { Service as ReferencesService } from '@backend/features/references';
import { Service as RemotesService } from '@backend/features/remotes';
import { Service as StashesService } from '@backend/features/stashes';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { Service as WorktreesService } from '@backend/features/worktrees';
import { readFailure } from '@core/runtime/failure';
import { layOutGraph, type GraphRow } from '@shared/graph/commit-graph';

/** The views of a repository tab. */
export type RepositoryView = 'status' | 'history' | 'search' | 'stash' | 'blame';

/** The pseudo hash of the "Uncommitted changes" row. */
export const WORKING_COPY = 'working-copy';

/** The scope and order of the graph (section 6.8). */
export interface HistoryOptions {
  scope: 'all' | 'current';
  remotes: boolean;
  tags: boolean;
  order: 'date' | 'topological';
  firstParent: boolean;
}

/** A file selected in the File status view. */
export interface StatusSelection {
  path: string;
  previousPath: string;
  area: 'staged' | 'unstaged' | 'conflict';
  status: string;
}

/** What the Blame view shows. */
export interface BlameTarget {
  path: string;
  commit: string;
  returnTo: RepositoryView;
}

const EMPTY_WORKING_COPY: WorkingCopy = {
  branch: '',
  head: '',
  upstream: '',
  ahead: 0,
  behind: 0,
  staged: [],
  unstaged: [],
  conflicts: [],
  sequence: null,
};

const ROW_BATCH_DELAY = 16;

/**
 * Everything one open repository shows: references, working copy, stashes,
 * the graph and the rows loaded so far, and the selection of each view. It
 * reloads only the parts the backend says changed.
 */
export class RepositorySession {
  active = false;
  private started = false;

  readonly view = signal<RepositoryView>('history');
  readonly references = signal<References>({
    head: '',
    branch: '',
    detached: false,
    unborn: false,
    references: [],
  });
  readonly workingCopy = signal<WorkingCopy>(EMPTY_WORKING_COPY);
  /** False until the status was read once: an empty working copy is not a clean one. */
  readonly workingCopyRead = signal(false);
  /** Why the last read of the status failed, "" when it did not. */
  readonly workingCopyFailure = signal('');
  private workingCopyReads = 0;
  readonly stashes = signal<Stash[]>([]);
  readonly remotes = signal<Remote[]>([]);
  readonly worktrees = signal<Worktree[]>([]);
  readonly gitFlow = signal<GitFlowSuggestion | undefined>(undefined);
  readonly lastFetch = signal(0);
  readonly loadingHistory = signal(false);

  readonly historyOptions = signal<HistoryOptions>({
    scope: 'all',
    remotes: true,
    tags: true,
    order: 'date',
    firstParent: false,
  });
  readonly topology = signal<GraphNode[]>([]);
  readonly truncated = signal(false);
  readonly rowsVersion = signal(0);
  private readonly rows = new Map<string, Commit>();
  private readonly requested = new Set<string>();
  private pendingRows: string[] = [];
  private rowTimer: ReturnType<typeof setTimeout> | undefined;

  readonly selectedCommits = signal<string[]>([]);
  readonly statusSelection = signal<StatusSelection | undefined>(undefined);
  readonly selectedStash = signal(0);
  readonly blameTarget = signal<BlameTarget | undefined>(undefined);
  readonly focusCommitBox = signal(0);
  /**
   * The protected branch the user already agreed to commit to. It holds only
   * while the repository stays on that branch: being on any other branch
   * clears it, so coming back asks again.
   */
  readonly confirmedProtectedBranch = signal('');

  readonly changeCount = computed(() => {
    const workingCopy = this.workingCopy();
    const paths = new Set<string>();
    for (const entry of [...(workingCopy.staged ?? []), ...(workingCopy.unstaged ?? [])]) {
      paths.add(entry.path);
    }
    for (const conflict of workingCopy.conflicts ?? []) {
      paths.add(conflict.path);
    }
    return paths.size;
  });

  /** The graph's commits, with the uncommitted row on top when dirty. */
  readonly graphNodes = computed<GraphNode[]>(() => {
    const nodes = this.topology();
    const head = this.references().head;
    if (this.changeCount() > 0 && head) {
      return [{ hash: WORKING_COPY, parents: [head] }, ...nodes];
    }
    if (this.changeCount() > 0 && nodes.length === 0) {
      return [{ hash: WORKING_COPY, parents: [] }];
    }
    return nodes;
  });

  readonly graphRows = computed<GraphRow[]>(() => layOutGraph(this.graphNodes()));

  readonly currentBranch = computed(() =>
    this.references().references?.find((reference) => reference.current),
  );

  constructor(readonly repositoryId: string) {}

  /** Loads everything the first time the tab shows. */
  activate(): void {
    if (this.started) {
      this.checkNow();
      return;
    }
    this.started = true;
    void this.refreshWorkingCopy().then(() => {
      if (this.changeCount() > 0 && this.view() === 'history') {
        this.selectedCommits.set([WORKING_COPY]);
      }
    });
    void this.refreshReferences();
    void this.refreshStashes();
    void this.refreshRemotes();
    void this.refreshWorktrees();
  }

  checkNow(): void {
    void DiffsService.CheckNow(this.repositoryId);
  }

  /** Reloads the parts a repository:changed event names. */
  changed(parts: string[]): void {
    if (!this.started) {
      return;
    }
    // Ahead and behind come with the status, so a change of references
    // (a push, a fetch) reloads it too.
    if (parts.includes('workingCopy') || parts.includes('head') || parts.includes('references')) {
      void this.refreshWorkingCopy();
    }
    if (parts.includes('references') || parts.includes('head')) {
      void this.refreshReferences();
    }
    if (parts.includes('stashes')) {
      void this.refreshStashes();
    }
    if (parts.includes('configuration')) {
      void this.refreshRemotes();
      void this.refreshGitFlow();
    }
  }

  async refreshWorkingCopy(): Promise<void> {
    const read = ++this.workingCopyReads;
    let failure = '';
    const workingCopy = await WorkingCopyService.Status(this.repositoryId).catch((error) => {
      failure = readFailure(error).message || 'Git could not read the status.';
      return undefined;
    });
    // A newer read says whether it still fails.
    if (read === this.workingCopyReads) {
      this.workingCopyFailure.set(failure);
    }
    if (workingCopy) {
      this.workingCopyRead.set(true);
      this.workingCopy.set(workingCopy);
      this.forgetConfirmationOffBranch(workingCopy.branch);
      this.keepSelectionsValid();
    }
  }

  private forgetConfirmationOffBranch(branch: string): void {
    if (this.confirmedProtectedBranch() && this.confirmedProtectedBranch() !== branch) {
      this.confirmedProtectedBranch.set('');
    }
  }

  /**
   * Moves a selection whose subject is gone: a file that left its list, or
   * the uncommitted changes row once the working copy is clean.
   */
  private keepSelectionsValid(): void {
    const workingCopy = this.workingCopy();
    const selection = this.statusSelection();
    if (selection) {
      const inArea = (entries: { path: string }[] | null) =>
        (entries ?? []).some((entry) => entry.path === selection.path);
      if (selection.area === 'conflict' && !inArea(workingCopy.conflicts)) {
        const staged = inArea(workingCopy.staged);
        this.statusSelection.set(
          staged || inArea(workingCopy.unstaged)
            ? {
                ...selection,
                area: staged ? 'staged' : 'unstaged',
                status: 'modified',
              }
            : undefined,
        );
      } else if (selection.area === 'staged' && !inArea(workingCopy.staged)) {
        this.statusSelection.set(
          inArea(workingCopy.unstaged) ? { ...selection, area: 'unstaged' } : undefined,
        );
      } else if (selection.area === 'unstaged' && !inArea(workingCopy.unstaged)) {
        this.statusSelection.set(
          inArea(workingCopy.staged) ? { ...selection, area: 'staged' } : undefined,
        );
      }
    }
    if (this.changeCount() === 0 && this.selectedCommits()[0] === WORKING_COPY) {
      this.selectedCommits.set(workingCopy.head ? [workingCopy.head] : []);
    }
  }

  async refreshReferences(): Promise<void> {
    const references = await ReferencesService.List(this.repositoryId).catch(() => undefined);
    if (references) {
      this.references.set(references);
      this.forgetConfirmationOffBranch(references.branch);
    }
    await Promise.all([this.refreshTopology(), this.refreshGitFlow(), this.refreshWorktrees()]);
    this.lastFetch.set(
      (await SynchronizationService.LastFetch(this.repositoryId).catch(() => 0)) ?? 0,
    );
  }

  async refreshTopology(): Promise<void> {
    this.loadingHistory.set(true);
    const options = this.historyOptions();
    const topology = await HistoryService.Topology(this.repositoryId, {
      scope: options.scope,
      remotes: options.remotes,
      tags: options.tags,
      order: options.order,
      firstParent: options.firstParent,
      hidden: [],
      limit: 0,
    }).catch(() => undefined);
    this.loadingHistory.set(false);
    if (topology) {
      this.topology.set(topology.nodes ?? []);
      this.truncated.set(topology.truncated);
    }
  }

  async refreshStashes(): Promise<void> {
    this.stashes.set((await StashesService.List(this.repositoryId).catch(() => [])) ?? []);
  }

  async refreshRemotes(): Promise<void> {
    this.remotes.set((await RemotesService.List(this.repositoryId).catch(() => [])) ?? []);
  }

  async refreshWorktrees(): Promise<void> {
    this.worktrees.set((await WorktreesService.List(this.repositoryId).catch(() => [])) ?? []);
  }

  async refreshGitFlow(): Promise<void> {
    this.gitFlow.set(await GitFlowService.Suggestion(this.repositoryId).catch(() => undefined));
  }

  setHistoryOptions(options: Partial<HistoryOptions>): void {
    this.historyOptions.update((current) => ({ ...current, ...options }));
    void this.refreshTopology();
  }

  /** A loaded row, or undefined; asks for it in the next batch. */
  row(hash: string): Commit | undefined {
    this.rowsVersion();
    const row = this.rows.get(hash);
    if (!row && hash !== WORKING_COPY && !this.requested.has(hash)) {
      this.requested.add(hash);
      this.pendingRows.push(hash);
      this.rowTimer ??= setTimeout(() => void this.loadRows(), ROW_BATCH_DELAY);
    }
    return row;
  }

  private async loadRows(): Promise<void> {
    const hashes = this.pendingRows;
    this.pendingRows = [];
    this.rowTimer = undefined;
    const commits = (await HistoryService.Commits(this.repositoryId, hashes).catch(() => [])) ?? [];
    for (const commit of commits) {
      this.rows.set(commit.hash, commit);
    }
    this.rowsVersion.update((version) => version + 1);
  }

  /** Adds rows the backend returned elsewhere, such as search results. */
  remember(commits: Commit[]): void {
    for (const commit of commits) {
      this.rows.set(commit.hash, commit);
    }
    this.rowsVersion.update((version) => version + 1);
  }

  /** Shows a commit in History. */
  showCommit(hash: string): void {
    this.view.set('history');
    this.selectedCommits.set([hash]);
  }
}
