import { inject, Injectable } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { StatusEntry } from '@backend/domain';
import { Service as ConflictsService } from '@backend/features/conflicts';
import { Service as CustomActionsService } from '@backend/features/customactions';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as PatchesService } from '@backend/features/patches';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { ContextMenuStore, SEPARATOR, type MenuItem } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { CustomActionRunner } from '@features/dialogs/custom-action-runner';

/** The file menu of the File status view (section 6.5). */
@Injectable()
export class StatusMenus {
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly workspace = inject(WorkspaceStore);
  private readonly runner = inject(CustomActionRunner);

  async fileMenu(
    event: MouseEvent,
    session: RepositorySession,
    entry: StatusEntry,
    staged: boolean,
  ): Promise<void> {
    event.preventDefault();
    const id = session.repositoryId;
    const path = entry.path;
    const root = this.workspace.active()?.path ?? '';
    const extension = path.includes('.') ? '*' + path.slice(path.lastIndexOf('.')) : '';
    const folder = path.includes('/') ? path.slice(0, path.lastIndexOf('/') + 1) : '';
    const ignore = (pattern: string, privately: boolean) =>
      void this.operations.run('Ignore', () => WorkingCopyService.Ignore(id, pattern, privately));
    const items: MenuItem[] = [
      staged
        ? {
            title: 'Unstage',
            icon: 'minus',
            run: () =>
              void this.operations.run('Unstage', () =>
                WorkingCopyService.UnstageFiles(id, [path]),
              ),
          }
        : {
            title: 'Stage',
            icon: 'plus',
            run: () =>
              void this.operations.run('Stage', () => WorkingCopyService.StageFiles(id, [path])),
          },
      {
        title: 'Discard changes…',
        icon: 'discard',
        danger: true,
        run: () => this.dialogs.show('discard', id, { paths: [path] }),
      },
      {
        title: 'Stash this file…',
        icon: 'stash',
        run: () => this.dialogs.show('stash', id, { paths: [path] }),
      },
      {
        title: 'Ignore',
        icon: 'hide',
        children: [
          {
            title: `This file (${path})`,
            run: () => ignore('/' + path, false),
          },
          ...(extension
            ? [
                {
                  title: `All ${extension} files`,
                  run: () => ignore(extension, false),
                },
              ]
            : []),
          ...(folder
            ? [
                {
                  title: `The folder ${folder}`,
                  run: () => ignore('/' + folder, false),
                },
              ]
            : []),
          SEPARATOR,
          {
            title: 'This file, only on this computer (.git/info/exclude)',
            run: () => ignore('/' + path, true),
          },
          {
            title: 'A custom pattern…',
            run: async () => {
              const pattern = await this.dialogs.ask({
                title: 'Ignore',
                label: 'Pattern for .gitignore',
                value: path,
                confirm: 'Ignore',
              });
              if (pattern) ignore(pattern.trim(), false);
            },
          },
        ],
      },
      {
        title: 'Stop tracking (keep the file)',
        disabled: entry.status === 'untracked',
        run: () =>
          void this.operations.run('Stop tracking', () =>
            WorkingCopyService.StopTracking(id, [path]),
          ),
      },
      {
        title: 'Remove (delete and stage)',
        danger: true,
        disabled: entry.status === 'untracked',
        run: () =>
          void this.operations.run('Remove', () => WorkingCopyService.RemoveFiles(id, [path])),
      },
      SEPARATOR,
      {
        title: 'Blame',
        icon: 'blame',
        disabled: entry.status === 'untracked' || entry.status === 'added',
        run: () => {
          session.blameTarget.set({ path, commit: '', returnTo: 'status' });
          session.view.set('blame');
        },
      },
      {
        title: 'Copy patch',
        icon: 'copy',
        run: () => void this.copyPatch(id, staged ? 'staged' : 'workingCopy', path),
      },
      SEPARATOR,
      {
        title: 'Open',
        icon: 'file',
        run: () => void EditorsService.OpenFile(root + '/' + path),
      },
      {
        title: 'Show in ' + FILE_MANAGER,
        icon: 'finder',
        run: () => void EditorsService.RevealFile(root + '/' + path),
      },
      {
        title: 'Copy path',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(path),
      },
    ];
    const custom = ((await CustomActionsService.List(id).catch(() => [])) ?? []).filter((action) =>
      (action.targets ?? []).includes('file'),
    );
    if (custom.length) {
      items.push(
        SEPARATOR,
        ...custom.map((action) => ({
          title: action.name,
          disabled: !action.approved,
          run: () => void this.runner.run(action, { repositoryId: id, file: path }),
        })),
      );
    }
    this.contextMenu.open(event, items);
  }

  conflictMenu(event: MouseEvent, session: RepositorySession, entry: StatusEntry): void {
    const id = session.repositoryId;
    this.contextMenu.open(event, [
      {
        title: 'Take ours',
        run: () =>
          void this.operations.runOutcome('Take ours', () =>
            ConflictsService.TakeSide(id, [entry.path], 'ours'),
          ),
      },
      {
        title: 'Take theirs',
        run: () =>
          void this.operations.runOutcome('Take theirs', () =>
            ConflictsService.TakeSide(id, [entry.path], 'theirs'),
          ),
      },
      {
        title: 'Mark resolved',
        run: () =>
          void this.operations.runOutcome('Mark resolved', () =>
            ConflictsService.MarkResolved(id, [entry.path], false),
          ),
      },
      {
        title: 'Open the merge tool',
        run: () =>
          void this.operations.runOutcome('Merge tool', () =>
            ConflictsService.OpenMergeTool(id, entry.path, ''),
          ),
      },
    ]);
  }

  private async copyPatch(id: string, source: string, path: string): Promise<void> {
    const patch = await this.operations.run('Create patch', () =>
      PatchesService.Create(id, source, [path]),
    );
    if (patch !== undefined) {
      await navigator.clipboard.writeText(patch);
      this.operations.notify('success', 'Patch copied', 'The patch is on the clipboard.');
    }
  }
}
