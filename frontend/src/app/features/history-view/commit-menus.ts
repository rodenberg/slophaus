import { inject, Injectable } from '@angular/core';
import { Service as CustomActionsService } from '@backend/features/customactions';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as IntegrationService } from '@backend/features/integration';
import { Service as PatchesService } from '@backend/features/patches';
import { Dialogs } from '@backend/features/windowing';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ContextMenuStore, SEPARATOR, type MenuItem } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { CustomActionRunner } from '@features/dialogs/custom-action-runner';
import { shortHash } from '@shared/format';

/**
 * The commit menu (mockup 06). It names the current branch in its items, so
 * "Reset feature/x to here" cannot be misread, and Reset says what each mode
 * does to the changes.
 */
@Injectable({ providedIn: 'root' })
export class CommitMenus {
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly actions = inject(RepositoryActions);
  private readonly runner = inject(CustomActionRunner);

  async open(event: MouseEvent, session: RepositorySession, hashes: string[]): Promise<void> {
    event.preventDefault();
    const id = session.repositoryId;
    const hash = hashes[0];
    const branch = session.references().branch || 'HEAD';
    const several = hashes.length > 1;
    const short = shortHash(hash);
    const webUrl = session.remotes()[0]?.webUrl;
    const items: MenuItem[] = [
      {
        title: `Check out ${short}`,
        icon: 'branch',
        disabled: several,
        run: () => void this.actions.checkout(hash),
      },
      {
        title: 'New branch here…',
        icon: 'plus',
        disabled: several,
        run: () => this.dialogs.show('newBranch', id, { startPoint: hash }),
      },
      {
        title: 'New tag here…',
        icon: 'tag',
        disabled: several,
        run: () => this.dialogs.show('tag', id, { commit: hash }),
      },
      SEPARATOR,
      {
        title: `Merge into ${branch}…`,
        icon: 'merge',
        disabled: several,
        run: () => this.dialogs.show('merge', id, { source: hash }),
      },
      {
        title: `Rebase ${branch} onto ${short}…`,
        icon: 'fork',
        disabled: several,
        run: () => this.dialogs.show('rebase', id, { onto: hash }),
      },
      {
        title: `Interactive rebase of ${branch} from here…`,
        icon: 'list',
        disabled: several,
        run: () => this.dialogs.show('interactiveRebase', id, { base: hash }),
      },
      {
        title: `Reset ${branch} to here`,
        icon: 'rewind',
        disabled: several,
        children: [
          {
            title: 'Soft: keep every change, staged',
            run: () => this.dialogs.show('reset', id, { commit: hash, mode: 'soft' }),
          },
          {
            title: 'Mixed: keep every change, unstaged',
            run: () => this.dialogs.show('reset', id, { commit: hash, mode: 'mixed' }),
          },
          {
            title: 'Hard: discard every change…',
            danger: true,
            run: () => this.dialogs.show('reset', id, { commit: hash, mode: 'hard' }),
          },
        ],
      },
      SEPARATOR,
      {
        title: several ? `Cherry-pick ${hashes.length} commits…` : 'Cherry-pick…',
        icon: 'cherry',
        run: () =>
          this.dialogs.show('pick', id, {
            commits: this.oldestFirst(session, hashes),
            mode: 'cherryPick',
          }),
      },
      {
        title: several ? `Revert ${hashes.length} commits…` : 'Revert…',
        icon: 'undo',
        run: () => this.dialogs.show('pick', id, { commits: hashes, mode: 'revert' }),
      },
      {
        title: 'Fixup staged changes into this commit',
        icon: 'patch',
        disabled: several,
        run: () => void this.fold(id, hash, false),
      },
      {
        title: 'Squash staged changes into this commit',
        disabled: several,
        run: () => void this.fold(id, hash, true),
      },
      SEPARATOR,
      {
        title: 'Copy patch',
        icon: 'copy',
        run: () => void this.copyPatch(id, hashes),
      },
      {
        title: 'Archive…',
        icon: 'archive',
        disabled: several,
        run: () => void this.archive(id, hash),
      },
      {
        title: 'Copy hash',
        icon: 'copy',
        shortcut: 'Mod+C',
        run: () => void navigator.clipboard.writeText(hashes.join(' ')),
      },
      {
        title: 'Open on the hosting site',
        icon: 'globe',
        disabled: !webUrl || several,
        run: () => void EditorsService.OpenAddress(`${webUrl}/commit/${hash}`),
      },
    ];
    const custom = ((await CustomActionsService.List(id).catch(() => [])) ?? []).filter((action) =>
      (action.targets ?? []).includes('commit'),
    );
    if (custom.length) {
      items.push(
        SEPARATOR,
        ...custom.map((action) => ({
          title: action.name,
          disabled: !action.approved,
          run: () => void this.runner.run(action, { repositoryId: id, commit: hash }),
        })),
      );
    }
    this.contextMenu.open(event, items);
  }

  private oldestFirst(session: RepositorySession, hashes: string[]): string[] {
    const order = session.graphNodes().map((node) => node.hash);
    return [...hashes].sort((first, second) => order.indexOf(second) - order.indexOf(first));
  }

  private async fold(id: string, hash: string, squash: boolean): Promise<void> {
    await this.operations.runOutcome(squash ? 'Squash into commit' : 'Fixup into commit', () =>
      IntegrationService.FoldInto(id, hash, squash),
    );
  }

  private async copyPatch(id: string, hashes: string[]): Promise<void> {
    const source = hashes.length > 1 ? `${hashes[hashes.length - 1]}^..${hashes[0]}` : hashes[0];
    const patch = await this.operations.run('Create patch', () =>
      PatchesService.Create(id, source, []),
    );
    if (patch !== undefined) {
      await navigator.clipboard.writeText(patch);
      this.operations.notify('success', 'Patch copied', 'The patch is on the clipboard.');
    }
  }

  private async archive(id: string, hash: string): Promise<void> {
    const destination = await this.operations.run('Archive', () =>
      Dialogs.SaveFile('Save the archive', '', `${shortHash(hash)}.zip`),
    );
    if (destination) {
      const format = destination.endsWith('.tar.gz')
        ? 'tar.gz'
        : destination.endsWith('.tar')
          ? 'tar'
          : 'zip';
      await this.operations.runOutcome('Archive', () =>
        PatchesService.Archive(id, hash, format, destination),
      );
    }
  }
}
