import { computed, inject, Injectable, signal } from '@angular/core';
import type { Repository, RepositoryGroup, RepositorySummary } from '@backend/domain';
import { ApplicationService } from '@backend/app';
import { Service as DiffsService } from '@backend/features/diffs';
import { Service as RepositoriesService } from '@backend/features/repositories';
import { Service as TabsService } from '@backend/features/tabs';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from './sessions-store';

const SUMMARY_INTERVAL = 3 * 60_000;

/**
 * The repository list, its groups and summaries, and the open tabs. An empty
 * active identifier is the Repositories tab.
 */
@Injectable({ providedIn: 'root' })
export class WorkspaceStore {
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);

  readonly repositories = signal<Repository[]>([]);
  readonly groups = signal<RepositoryGroup[]>([]);
  readonly summaries = signal<Record<string, RepositorySummary>>({});
  readonly openIds = signal<string[]>([]);
  readonly activeId = signal('');
  readonly loaded = signal(false);

  readonly openRepositories = computed(() => {
    const byId = new Map(this.repositories().map((repository) => [repository.id, repository]));
    return this.openIds()
      .map((id) => byId.get(id))
      .filter((repository): repository is Repository => !!repository);
  });

  readonly active = computed(() =>
    this.repositories().find((repository) => repository.id === this.activeId()),
  );

  constructor() {
    if (!inDesktopHost()) {
      this.loaded.set(true);
      return;
    }
    void this.load();
    onRuntimeEvent('repository:list-changed', () => void this.refreshList());
    onRuntimeEvent<{ repositoryId: string }>(
      'repository:open',
      (event) => void this.open(event.repositoryId),
    );
    onRuntimeEvent<{ repositoryId: string; parts: string[] }>('repository:changed', (event) => {
      if (
        event.parts.some(
          (part) => part === 'workingCopy' || part === 'references' || part === 'head',
        )
      ) {
        void this.refreshSummaries([event.repositoryId]);
      }
    });
    setInterval(() => void this.refreshSummaries(), SUMMARY_INTERVAL);
  }

  private async load(): Promise<void> {
    await this.refreshList();
    const tabs = (await TabsService.List()) ?? [];
    const existing = new Set(this.repositories().map((repository) => repository.id));
    this.openIds.set(tabs.map((tab) => tab.repositoryId).filter((id) => existing.has(id)));
    const active = tabs.find((tab) => tab.active && existing.has(tab.repositoryId));
    this.loaded.set(true);
    for (const id of (await ApplicationService.TakeLaunchRepositories()) ?? []) {
      await this.open(id);
    }
    if (active && !this.activeId()) {
      await this.activate(active.repositoryId);
    }
    void this.refreshSummaries();
  }

  async refreshList(): Promise<void> {
    const [repositories, groups] = await Promise.all([
      RepositoriesService.List(),
      RepositoriesService.Groups(),
    ]);
    this.repositories.set(repositories ?? []);
    this.groups.set(groups ?? []);
  }

  async refreshSummaries(identifiers?: string[]): Promise<void> {
    const ids = identifiers ?? this.repositories().map((repository) => repository.id);
    if (ids.length === 0) {
      return;
    }
    const summaries = (await RepositoriesService.Summaries(ids)) ?? [];
    this.summaries.update((current) => {
      const next = { ...current };
      for (const summary of summaries) {
        next[summary.repositoryId] = summary;
      }
      return next;
    });
  }

  async open(repositoryId: string): Promise<void> {
    if (!this.repositories().some((repository) => repository.id === repositoryId)) {
      await this.refreshList();
    }
    if (!this.openIds().includes(repositoryId)) {
      this.openIds.update((ids) => [...ids, repositoryId]);
    }
    await TabsService.Open(repositoryId);
    await this.activate(repositoryId);
    void RepositoriesService.MarkOpened(repositoryId);
  }

  async activate(repositoryId: string): Promise<void> {
    const previous = this.activeId();
    this.activeId.set(repositoryId);
    await TabsService.Activate(repositoryId);
    if (previous && previous !== repositoryId && this.openIds().includes(previous)) {
      void DiffsService.Watch(previous, false);
    }
    if (repositoryId) {
      this.sessions.session(repositoryId).activate();
      void DiffsService.Watch(repositoryId, true);
    } else {
      void this.refreshSummaries();
    }
  }

  async close(repositoryId: string): Promise<void> {
    const ids = this.openIds();
    const index = ids.indexOf(repositoryId);
    this.openIds.set(ids.filter((id) => id !== repositoryId));
    await TabsService.Close(repositoryId);
    void DiffsService.Unwatch(repositoryId);
    this.sessions.drop(repositoryId);
    if (this.activeId() === repositoryId) {
      const remaining = this.openIds();
      await this.activate(remaining[Math.min(index, remaining.length - 1)] ?? '');
    }
  }

  async reorderTabs(ids: string[]): Promise<void> {
    this.openIds.set(ids);
    await TabsService.Reorder(ids);
  }

  /** Moves to the next or previous tab, the Repositories tab included. */
  cycle(step: number): void {
    const order = ['', ...this.openIds()];
    const index = order.indexOf(this.activeId());
    void this.activate(order[(index + step + order.length) % order.length]);
  }

  async add(path: string): Promise<Repository | undefined> {
    const repository = await this.operations.run('Add repository', () =>
      RepositoriesService.Add(path),
    );
    if (repository) {
      await this.refreshList();
      await this.open(repository.id);
    }
    return repository;
  }
}
