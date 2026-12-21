import { Component, computed, inject, signal } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import { FormsModule } from '@angular/forms';
import type { Repository, RepositoryGroup } from '@backend/domain';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as RepositoriesService } from '@backend/features/repositories';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ContextMenuStore, SEPARATOR, type MenuItem } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { Icon } from '@shared/icon';

interface GroupView {
  group?: RepositoryGroup;
  repositories: Repository[];
}

/**
 * The Repositories tab (mockup 10): every repository in groups with its
 * branch, ahead and behind, and changes. Double click opens it.
 */
@Component({
  selector: 'app-repository-browser',
  imports: [Icon, FormsModule],
  templateUrl: './repository-browser.html',
  styleUrl: './repository-browser.css',
})
export class RepositoryBrowser {
  protected readonly workspace = inject(WorkspaceStore);
  protected readonly actions = inject(RepositoryActions);
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  private readonly contextMenu = inject(ContextMenuStore);
  protected readonly settings = inject(SettingsStore);
  protected readonly filter = signal('');
  protected readonly collapsed = signal(new Set<string>());
  protected readonly dragging = signal('');

  protected readonly groups = computed<GroupView[]>(() => {
    const filter = this.filter().trim().toLowerCase();
    const visible = this.workspace
      .repositories()
      .filter((repository) => !repository.hidden || filter)
      .filter(
        (repository) =>
          !filter ||
          repository.name.toLowerCase().includes(filter) ||
          repository.path.toLowerCase().includes(filter),
      );
    const views: GroupView[] = this.workspace.groups().map((group) => ({
      group,
      repositories: visible.filter((repository) => repository.groupId === group.id),
    }));
    const ungrouped = visible.filter(
      (repository) =>
        !repository.groupId ||
        !this.workspace.groups().some((group) => group.id === repository.groupId),
    );
    return [...views, { repositories: ungrouped }];
  });

  protected readonly empty = computed(
    () => this.workspace.loaded() && this.workspace.repositories().length === 0,
  );

  protected summaryOf(id: string) {
    return this.workspace.summaries()[id];
  }

  protected toggle(groupId: string): void {
    const next = new Set(this.collapsed());
    if (next.has(groupId)) next.delete(groupId);
    else next.add(groupId);
    this.collapsed.set(next);
  }

  protected open(repository: Repository): void {
    void this.workspace.open(repository.id);
  }

  protected drop(groupId: string): void {
    const id = this.dragging();
    this.dragging.set('');
    if (id)
      void this.operations.run('Move repository', () => RepositoriesService.SetGroup(id, groupId));
  }

  protected async newGroup(): Promise<void> {
    const name = await this.dialogs.ask({
      title: 'New group',
      label: 'Name',
      value: '',
      confirm: 'Create group',
    });
    if (name)
      await this.operations.run('New group', () => RepositoriesService.CreateGroup(name.trim()));
  }

  protected groupMenu(event: MouseEvent, group: RepositoryGroup): void {
    this.contextMenu.open(event, [
      {
        title: 'Rename…',
        icon: 'edit',
        run: async () => {
          const name = await this.dialogs.ask({
            title: 'Rename group',
            label: 'Name',
            value: group.name,
            confirm: 'Rename',
          });
          if (name)
            await this.operations.run('Rename group', () =>
              RepositoriesService.UpdateGroup({ ...group, name: name.trim() }),
            );
        },
      },
      {
        title: group.pinned ? 'Unpin' : 'Pin to the top',
        icon: 'pin',
        run: () =>
          void this.operations.run('Pin group', () =>
            RepositoriesService.UpdateGroup({
              ...group,
              pinned: !group.pinned,
            }),
          ),
      },
      SEPARATOR,
      {
        title: 'Delete the group (keeps its repositories)',
        icon: 'trash',
        danger: true,
        run: () =>
          void this.operations.run('Delete group', () => RepositoriesService.DeleteGroup(group.id)),
      },
    ]);
  }

  protected menu(event: MouseEvent, repository: Repository): void {
    const groups: MenuItem[] = [
      ...this.workspace.groups().map((group) => ({
        title: group.name,
        run: () =>
          void this.operations.run('Move', () =>
            RepositoriesService.SetGroup(repository.id, group.id),
          ),
      })),
      SEPARATOR,
      {
        title: 'No group',
        run: () =>
          void this.operations.run('Move', () => RepositoriesService.SetGroup(repository.id, '')),
      },
    ];
    this.contextMenu.open(event, [
      {
        title: 'Open',
        icon: 'folderOpen',
        disabled: repository.missing,
        run: () => this.open(repository),
      },
      {
        title: 'Show in ' + FILE_MANAGER,
        icon: 'finder',
        disabled: repository.missing,
        run: () => void EditorsService.Reveal(repository.path),
      },
      {
        title: 'Copy path',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(repository.path),
      },
      SEPARATOR,
      {
        title: 'Rename…',
        icon: 'edit',
        run: async () => {
          const name = await this.dialogs.ask({
            title: 'Rename',
            label: 'Name in the list (the folder keeps its name)',
            value: repository.name,
            confirm: 'Rename',
          });
          if (name)
            await this.operations.run('Rename', () =>
              RepositoriesService.Rename(repository.id, name),
            );
        },
      },
      { title: 'Move to group', icon: 'folder', children: groups },
      {
        title: repository.pinned ? 'Unpin' : 'Pin to the top',
        icon: 'pin',
        run: () =>
          void this.operations.run('Pin', () =>
            RepositoriesService.SetPinned(repository.id, !repository.pinned),
          ),
      },
      {
        title: repository.hidden ? 'Show' : 'Hide',
        icon: repository.hidden ? 'show' : 'hide',
        run: () =>
          void this.operations.run('Hide', () =>
            RepositoriesService.SetHidden(repository.id, !repository.hidden),
          ),
      },
      ...(repository.missing
        ? [
            {
              title: 'Locate…',
              icon: 'search' as const,
              run: () => void this.locate(repository),
            },
          ]
        : []),
      SEPARATOR,
      {
        title: 'Remove from the list (files stay)',
        icon: 'trash',
        danger: true,
        run: () => void this.remove(repository),
      },
    ]);
  }

  private async locate(repository: Repository): Promise<void> {
    const { Dialogs } = await import('@backend/features/windowing');
    const path = await Dialogs.PickFolder(`Where is ${repository.name}?`, '');
    if (path)
      await this.operations.run('Locate', () => RepositoriesService.Locate(repository.id, path));
  }

  private async remove(repository: Repository): Promise<void> {
    const confirmed = await this.dialogs.confirm({
      title: `Remove ${repository.name}?`,
      message: 'It leaves the list. The folder and its files are not touched.',
      confirm: 'Remove',
    });
    if (confirmed) {
      if (this.workspace.openIds().includes(repository.id))
        await this.workspace.close(repository.id);
      await this.operations.run('Remove', () => RepositoriesService.Remove(repository.id));
    }
  }
}
