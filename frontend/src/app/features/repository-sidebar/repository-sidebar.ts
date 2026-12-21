import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Reference, Stash, Worktree } from '@backend/domain';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession, RepositoryView } from '@core/workspace/repository-session';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { shortAge } from '@shared/format';
import { Icon, type IconName } from '@shared/icon';
import { branchRows, type BranchNode } from './branch-tree';
import { SidebarMenus } from './sidebar-menus';

interface Section {
  id: string;
  title: string;
  count: number;
}

/**
 * Workspace views and references (section 7.5). Sections can be collapsed;
 * a filter narrows every section; single click selects in History, double
 * click checks out a branch or opens a stash or worktree.
 */
@Component({
  selector: 'app-repository-sidebar',
  imports: [Icon, FormsModule],
  providers: [SidebarMenus],
  templateUrl: './repository-sidebar.html',
  styleUrl: './repository-sidebar.css',
})
export class RepositorySidebar {
  readonly session = input.required<RepositorySession>();
  protected readonly preferences = inject(ViewPreferences);
  protected readonly menus = inject(SidebarMenus);
  private readonly workspace = inject(WorkspaceStore);
  protected readonly filter = signal('');
  protected readonly filtering = signal(false);
  private readonly collapsedFolders = signal(new Set<string>());
  protected readonly shortAge = shortAge;

  protected readonly views: {
    id: RepositoryView;
    title: string;
    icon: IconName;
  }[] = [
    { id: 'status', title: 'File status', icon: 'list' },
    { id: 'history', title: 'History', icon: 'commit' },
    { id: 'search', title: 'Search', icon: 'search' },
  ];

  private matches(name: string): boolean {
    const filter = this.filter().trim().toLowerCase();
    return !filter || name.toLowerCase().includes(filter);
  }

  private readonly references = computed(() =>
    (this.session().references().references ?? []).filter((reference) =>
      this.matches(reference.name),
    ),
  );
  protected readonly locals = computed(() =>
    branchRows(
      this.references().filter((reference) => reference.kind === 'local'),
      this.collapsedFolders(),
    ),
  );
  protected readonly tags = computed(() =>
    this.references()
      .filter((reference) => reference.kind === 'tag')
      .sort((first, second) => second.committedAt - first.committedAt),
  );
  protected readonly remotes = computed(() =>
    this.session()
      .remotes()
      .map((remote) => ({
        remote,
        rows: branchRows(
          this.references().filter(
            (reference) => reference.kind === 'remote' && reference.remote === remote.name,
          ),
          this.collapsedFolders(),
          remote.name + '/',
        ),
      })),
  );
  protected readonly stashes = computed(() =>
    this.session()
      .stashes()
      .filter((stash) => this.matches(stash.message)),
  );
  protected readonly worktrees = computed(() =>
    this.session()
      .worktrees()
      .filter((worktree) => !worktree.main && this.matches(worktree.path)),
  );

  protected readonly sections = computed<Section[]>(() => {
    const counts: Record<string, number> = {
      branches: this.locals().filter((row) => !row.folder).length,
      tags: this.tags().length,
      remotes: this.session().remotes().length,
      stashes: this.stashes().length,
      worktrees: this.worktrees().length,
    };
    const titles: Record<string, string> = {
      workspace: 'Workspace',
      branches: 'Branches',
      tags: 'Tags',
      remotes: 'Remotes',
      stashes: 'Stashes',
      worktrees: 'Worktrees',
    };
    return this.preferences
      .sidebarSections()
      .map((id) => ({ id, title: titles[id] ?? id, count: counts[id] ?? 0 }));
  });

  protected collapsed(id: string): boolean {
    return this.preferences.collapsedSections().includes(id);
  }

  protected toggleSection(id: string): void {
    this.preferences.collapsedSections.update((sections) =>
      sections.includes(id) ? sections.filter((section) => section !== id) : [...sections, id],
    );
  }

  protected toggleFolder(key: string): void {
    this.collapsedFolders.update((folders) => {
      const next = new Set(folders);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  protected folderCollapsed(key: string): boolean {
    return this.collapsedFolders().has(key);
  }

  protected showView(view: RepositoryView): void {
    this.session().view.set(view);
  }

  protected select(reference: Reference): void {
    this.session().showCommit(reference.commit);
  }

  protected openBranch(row: BranchNode): void {
    if (row.reference) {
      this.menus.checkout(this.session(), row.reference);
    }
  }

  protected openStash(stash: Stash): void {
    this.session().selectedStash.set(stash.index);
    this.session().view.set('stash');
  }

  protected openWorktree(worktree: Worktree): void {
    void this.workspace.add(worktree.path);
  }

  protected folderName(path: string): string {
    return path.split('/').pop() ?? path;
  }

  protected toggleFilter(): void {
    this.filtering.update((filtering) => !filtering);
    if (!this.filtering()) {
      this.filter.set('');
    }
  }
}
