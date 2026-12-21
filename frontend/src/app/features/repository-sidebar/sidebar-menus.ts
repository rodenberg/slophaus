import { inject, Injectable } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { Reference, Remote, Stash, Worktree } from '@backend/domain';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as ReferencesService } from '@backend/features/references';
import { Service as RemotesService } from '@backend/features/remotes';
import { Service as StashesService } from '@backend/features/stashes';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { Service as WorktreesService } from '@backend/features/worktrees';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ContextMenuStore, SEPARATOR, type MenuItem } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession } from '@core/workspace/repository-session';
import { WorkspaceStore } from '@core/workspace/workspace-store';

/** The context menus of the sidebar rows, one per row type (section 7.5). */
@Injectable()
export class SidebarMenus {
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly actions = inject(RepositoryActions);
  private readonly preferences = inject(ViewPreferences);
  private readonly workspace = inject(WorkspaceStore);

  checkout(session: RepositorySession, reference: Reference): void {
    if (reference.kind === 'local' && reference.current) {
      return;
    }
    if (reference.worktreePath) {
      this.operations.notify(
        'info',
        'Checked out elsewhere',
        `${reference.name} is checked out in ${reference.worktreePath}. A branch cannot be checked out twice.`,
      );
      return;
    }
    void this.actions.checkout(reference.name, reference.kind === 'remote');
  }

  branchMenu(event: MouseEvent, session: RepositorySession, reference: Reference): void {
    const id = session.repositoryId;
    const current = session.references().branch;
    const items: MenuItem[] = [
      {
        title: `Check out ${reference.name}`,
        icon: 'branch',
        disabled: reference.current,
        run: () => this.checkout(session, reference),
      },
      SEPARATOR,
      {
        title: `Merge ${reference.name} into ${current}`,
        icon: 'merge',
        disabled: reference.current || !current,
        run: () => this.dialogs.show('merge', id, { source: reference.name }),
      },
      {
        title: `Rebase ${current} onto ${reference.name}`,
        icon: 'fork',
        disabled: reference.current || !current,
        run: () => this.dialogs.show('rebase', id, { onto: reference.name }),
      },
      SEPARATOR,
      {
        title: 'New branch from here…',
        icon: 'plus',
        run: () => this.dialogs.show('newBranch', id, { startPoint: reference.name }),
      },
      {
        title: 'Rename…',
        icon: 'edit',
        run: () =>
          this.dialogs.show('renameBranch', id, {
            name: reference.name,
            upstream: reference.upstream,
          }),
      },
      {
        title: `Push ${reference.name}…`,
        icon: 'push',
        run: () => this.dialogs.show('push', id, { branch: reference.name }),
      },
      {
        title: 'Track remote branch',
        icon: 'cloud',
        children: [
          ...(session
            .references()
            .references?.filter((candidate) => candidate.kind === 'remote')
            .slice(0, 30)
            .map((remote) => ({
              title: remote.name,
              run: () =>
                void this.operations.runOutcome('Set upstream', () =>
                  ReferencesService.SetUpstream(id, reference.name, remote.name),
                ),
            })) ?? []),
          SEPARATOR,
          {
            title: 'Stop tracking',
            disabled: !reference.upstream,
            run: () =>
              void this.operations.runOutcome('Stop tracking', () =>
                ReferencesService.SetUpstream(id, reference.name, ''),
              ),
          },
        ],
      },
      {
        title: 'Add a worktree for it…',
        icon: 'tree',
        disabled: reference.current,
        run: () => this.dialogs.show('addWorktree', id, { branch: reference.name }),
      },
      {
        title: 'Copy name',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(reference.name),
      },
      SEPARATOR,
      {
        title: `Delete ${reference.name}…`,
        icon: 'trash',
        danger: true,
        disabled: reference.current,
        run: () =>
          this.dialogs.show('deleteBranch', id, {
            name: reference.name,
            upstream: reference.upstream,
          }),
      },
    ];
    this.contextMenu.open(event, items);
  }

  remoteBranchMenu(event: MouseEvent, session: RepositorySession, reference: Reference): void {
    const id = session.repositoryId;
    const current = session.references().branch;
    this.contextMenu.open(event, [
      {
        title: `Check out as a tracking branch`,
        icon: 'branch',
        run: () => void this.actions.checkout(reference.name, true),
      },
      {
        title: `Merge ${reference.name} into ${current}`,
        icon: 'merge',
        disabled: !current,
        run: () => this.dialogs.show('merge', id, { source: reference.name }),
      },
      {
        title: `Rebase ${current} onto ${reference.name}`,
        icon: 'fork',
        disabled: !current,
        run: () => this.dialogs.show('rebase', id, { onto: reference.name }),
      },
      {
        title: 'New branch from here…',
        icon: 'plus',
        run: () =>
          this.dialogs.show('newBranch', id, {
            startPoint: reference.name,
            track: true,
          }),
      },
      {
        title: 'Copy name',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(reference.name),
      },
      SEPARATOR,
      {
        title: `Delete ${reference.name} on ${reference.remote}…`,
        icon: 'trash',
        danger: true,
        run: () =>
          this.dialogs.show('deleteBranch', id, {
            name: reference.name,
            remoteOnly: true,
          }),
      },
    ]);
  }

  tagMenu(event: MouseEvent, session: RepositorySession, tag: Reference): void {
    const id = session.repositoryId;
    const remote = session.remotes()[0]?.name ?? '';
    this.contextMenu.open(event, [
      {
        title: 'Check out (detached)',
        icon: 'tag',
        run: () => void this.actions.checkout(tag.name),
      },
      {
        title: 'New branch from here…',
        icon: 'plus',
        run: () => this.dialogs.show('newBranch', id, { startPoint: tag.name }),
      },
      {
        title: `Push to ${remote || 'remote'}`,
        icon: 'push',
        disabled: !remote,
        run: () =>
          void this.operations.runOutcome('Push tag', () =>
            ReferencesService.PushTags(id, remote, tag.name),
          ),
      },
      {
        title: 'Copy name',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(tag.name),
      },
      SEPARATOR,
      {
        title: `Delete ${tag.name}…`,
        icon: 'trash',
        danger: true,
        run: async () => {
          const confirmed = await this.dialogs.confirm({
            title: `Delete ${tag.name}?`,
            message: remote
              ? `Also delete it on ${remote}? Choose below.`
              : 'The tag is deleted locally.',
            confirm: 'Delete locally',
            danger: true,
          });
          if (confirmed) {
            await this.operations.runOutcome('Delete tag', () =>
              ReferencesService.DeleteTag(id, tag.name, '', false),
            );
            this.actions.offerUndo(`Deleted ${tag.name}`);
          }
        },
      },
      {
        title: `Delete ${tag.name} here and on ${remote}…`,
        icon: 'trash',
        danger: true,
        disabled: !remote,
        run: async () => {
          const confirmed = await this.dialogs.confirm({
            title: `Delete ${tag.name} everywhere?`,
            message: `It is deleted locally and on ${remote}.`,
            confirm: 'Delete',
            danger: true,
          });
          if (confirmed) {
            await this.operations.runOutcome('Delete tag', () =>
              ReferencesService.DeleteTag(id, tag.name, remote, false),
            );
          }
        },
      },
    ]);
  }

  remoteMenu(event: MouseEvent, session: RepositorySession, remote: Remote): void {
    const id = session.repositoryId;
    this.contextMenu.open(event, [
      {
        title: `Fetch ${remote.name}`,
        icon: 'fetch',
        run: () =>
          void this.operations.runOutcome('Fetch', () =>
            SynchronizationService.Fetch(
              id,
              { remote: remote.name, prune: false, tags: false },
              false,
            ),
          ),
      },
      {
        title: `Prune ${remote.name}`,
        icon: 'eraser',
        run: () => void this.operations.run('Prune', () => RemotesService.Prune(id, remote.name)),
      },
      {
        title: 'Open on the hosting site',
        icon: 'globe',
        disabled: !remote.webUrl,
        run: () => void EditorsService.OpenAddress(remote.webUrl),
      },
      {
        title: remote.fetchUrl.startsWith('http') ? 'Switch to SSH' : 'Switch to HTTPS',
        icon: 'swap',
        run: () =>
          void this.operations.run('Switch protocol', () => RemotesService.Switch(id, remote.name)),
      },
      {
        title: 'Copy address',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(remote.fetchUrl),
      },
      SEPARATOR,
      {
        title: 'Edit remotes…',
        icon: 'settings',
        run: () => this.dialogs.show('repositorySettings', id, { tab: 'remotes' }),
      },
    ]);
  }

  stashMenu(event: MouseEvent, session: RepositorySession, stash: Stash): void {
    const id = session.repositoryId;
    this.contextMenu.open(event, [
      {
        title: 'Apply',
        icon: 'download',
        run: () =>
          void this.operations.runOutcome('Apply stash', () =>
            StashesService.Apply(id, stash.index, true),
          ),
      },
      {
        title: 'Pop (apply and delete)',
        icon: 'upload',
        run: () =>
          void this.operations.runOutcome('Pop stash', () =>
            StashesService.Pop(id, stash.index, true),
          ),
      },
      {
        title: 'Branch from stash…',
        icon: 'branch',
        run: async () => {
          const name = await this.dialogs.ask({
            title: 'Branch from stash',
            label: 'Branch name',
            value: '',
            confirm: 'Create branch',
          });
          if (name) {
            await this.operations.runOutcome('Branch from stash', () =>
              StashesService.Branch(id, stash.index, name.trim()),
            );
          }
        },
      },
      {
        title: 'Rename…',
        icon: 'edit',
        run: async () => {
          const message = await this.dialogs.ask({
            title: 'Rename stash',
            label: 'Message',
            value: stash.message,
            confirm: 'Rename',
          });
          if (message) {
            await this.operations.runOutcome('Rename stash', () =>
              StashesService.Rename(id, stash.index, message.trim()),
            );
          }
        },
      },
      SEPARATOR,
      {
        title: 'Delete…',
        icon: 'trash',
        danger: true,
        run: async () => {
          const confirmed = await this.dialogs.confirm({
            title: 'Delete this stash?',
            message: `"${stash.message}" can be recovered for the safety period.`,
            confirm: 'Delete',
            danger: true,
          });
          if (confirmed) {
            await this.operations.runOutcome('Delete stash', () =>
              StashesService.Drop(id, stash.index),
            );
            this.actions.offerUndo('Deleted a stash');
          }
        },
      },
    ]);
  }

  worktreeMenu(event: MouseEvent, session: RepositorySession, worktree: Worktree): void {
    const id = session.repositoryId;
    this.contextMenu.open(event, [
      {
        title: 'Open in a new tab',
        icon: 'external',
        run: () => void this.workspace.add(worktree.path),
      },
      {
        title: 'Show in ' + FILE_MANAGER,
        icon: 'finder',
        run: () => void EditorsService.Reveal(worktree.path),
      },
      {
        title: worktree.locked ? 'Unlock' : 'Lock',
        icon: worktree.locked ? 'unlock' : 'lock',
        run: () =>
          void this.operations.runOutcome('Lock', () =>
            WorktreesService.SetLocked(id, worktree.path, !worktree.locked),
          ),
      },
      {
        title: 'Prune missing worktrees',
        icon: 'eraser',
        run: () => void this.operations.runOutcome('Prune', () => WorktreesService.Prune(id)),
      },
      SEPARATOR,
      {
        title: 'Remove…',
        icon: 'trash',
        danger: true,
        run: async () => {
          const risks = await WorktreesService.Risks(id, worktree.path);
          const details = [
            ...(risks.changedFiles ? [`${risks.changedFiles} uncommitted files`] : []),
            ...(risks.unmergedCommits ?? []).map((commit) => 'Only on this branch: ' + commit),
          ];
          const confirmed = await this.dialogs.confirm({
            title: 'Remove this worktree?',
            message: details.length
              ? 'This would be lost:'
              : `The folder ${worktree.path} is deleted. Its branch stays.`,
            details,
            confirm: 'Remove',
            danger: true,
          });
          if (confirmed) {
            await this.operations.runOutcome('Remove worktree', () =>
              WorktreesService.Remove(id, worktree.path, details.length > 0),
            );
          }
        },
      },
    ]);
  }

  sectionMenu(event: MouseEvent, session: RepositorySession, section: string): void {
    const id = session.repositoryId;
    const items: MenuItem[] = [];
    if (section === 'branches')
      items.push({
        title: 'New branch…',
        icon: 'plus',
        run: () => this.dialogs.show('newBranch', id),
      });
    if (section === 'tags')
      items.push({
        title: 'New tag…',
        icon: 'plus',
        run: () => this.dialogs.show('tag', id),
      });
    if (section === 'remotes')
      items.push({
        title: 'Add remote…',
        icon: 'plus',
        run: () => this.dialogs.show('addRemote', id),
      });
    if (section === 'stashes')
      items.push({
        title: 'Stash changes…',
        icon: 'plus',
        run: () => this.dialogs.show('stash', id),
      });
    if (section === 'worktrees')
      items.push({
        title: 'Add worktree…',
        icon: 'plus',
        run: () => this.dialogs.show('addWorktree', id),
      });
    if (section !== 'workspace') {
      items.push(SEPARATOR, {
        title: 'Hide this section',
        run: () =>
          this.preferences.sidebarSections.update((sections) =>
            sections.filter((candidate) => candidate !== section),
          ),
      });
    }
    this.contextMenu.open(event, items);
  }
}
