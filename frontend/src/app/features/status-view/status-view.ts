import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { FileChange, StatusEntry } from '@backend/domain';
import { Service as DiffsService } from '@backend/features/diffs';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { RepositoryActions } from '@core/commands/repository-actions';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { SettingsStore } from '@core/settings/settings-store';
import type { RepositorySession, StatusSelection } from '@core/workspace/repository-session';
import { DiffView, type DiffAction, type HunkAction } from '@shared/diff/diff-view';
import { IconButton } from '@shared/icon-button';
import { StatusLetter } from '@shared/status-letter';
import { CommitBox } from './commit-box';
import { ConflictEditor } from './conflict-editor';
import { FileList } from './file-list';
import { StatusMenus } from './status-menus';

/**
 * File status (mockup 02): conflicts first, then staged and unstaged files,
 * the diff of the selected file with hunk and line staging, and the commit
 * box. In the "single" staging mode one list has checkboxes instead.
 */
@Component({
  selector: 'app-status-view',
  imports: [FileList, DiffView, CommitBox, ConflictEditor, IconButton, StatusLetter, FormsModule],
  providers: [StatusMenus],
  templateUrl: './status-view.html',
  styleUrl: './status-view.css',
  host: { '(keydown.space)': 'toggleSelected($event)' },
})
export class StatusView {
  readonly session = input.required<RepositorySession>();
  /** Inside History, for the "Uncommitted changes" row: no commit box. */
  readonly embedded = input(false);
  protected readonly preferences = inject(ViewPreferences);
  private readonly settings = inject(SettingsStore);
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly menus = inject(StatusMenus);

  protected readonly filter = signal('');
  protected readonly sortBy = signal<'path' | 'name' | 'status'>('path');
  protected readonly diff = signal<FileChange | undefined>(undefined);
  protected readonly force = signal(false);

  protected readonly single = computed(
    () =>
      this.settings.get('workingCopy.stagingMode') !== 'split' &&
      this.settings.get('workingCopy.stagingMode') !== '',
  );

  private matches = (entry: { path: string }) =>
    !this.filter() || entry.path.toLowerCase().includes(this.filter().toLowerCase());
  protected readonly staged = computed(() =>
    (this.session().workingCopy().staged ?? []).filter(this.matches),
  );
  protected readonly unstaged = computed(() =>
    (this.session().workingCopy().unstaged ?? []).filter(this.matches),
  );
  protected readonly conflicts = computed(() =>
    (this.session().workingCopy().conflicts ?? []).filter(this.matches).map(
      (conflict) =>
        ({
          path: conflict.path,
          previousPath: '',
          status: 'conflict',
          additions: 0,
          deletions: 0,
          binary: conflict.binary,
          submodule: false,
          largeFile: false,
        }) as unknown as StatusEntry,
    ),
  );
  protected readonly combined = computed(() => {
    const byPath = new Map<string, StatusEntry>();
    for (const entry of [...this.unstaged(), ...this.staged()]) {
      byPath.set(entry.path, entry);
    }
    return [...byPath.values()];
  });
  private readonly stagedPaths = computed(() => new Set(this.staged().map((entry) => entry.path)));
  protected readonly isStaged = (entry: StatusEntry) =>
    this.stagedPaths().has(entry.path) &&
    !this.unstaged().some((other) => other.path === entry.path);
  protected readonly partlyStaged = computed(() =>
    this.staged().filter((entry) => this.unstaged().some((other) => other.path === entry.path)),
  );

  protected readonly selection = computed(() => this.session().statusSelection());
  protected readonly conflictSelected = computed(() => this.selection()?.area === 'conflict');

  protected readonly diffActions = computed<DiffAction[]>(() => {
    const selection = this.selection();
    if (!selection || selection.area === 'conflict') return [];
    if (selection.area === 'staged') return [{ action: 'unstage', label: 'Unstage' }];
    return [
      { action: 'stage', label: 'Stage' },
      { action: 'discard', label: 'Discard', tone: 'danger' },
    ];
  });

  constructor() {
    // Keeps the selection on a file that still exists, and loads its diff.
    effect(() => {
      const workingCopy = this.session().workingCopy();
      const selection = this.session().statusSelection();
      const force = this.force();
      void this.loadDiff(selection, force, workingCopy.head);
    });
  }

  private async loadDiff(
    selection: StatusSelection | undefined,
    force: boolean,
    _head: string,
  ): Promise<void> {
    if (!selection || selection.area === 'conflict') {
      this.diff.set(undefined);
      return;
    }
    const kind =
      selection.area === 'staged'
        ? 'staged'
        : selection.status === 'untracked'
          ? 'untracked'
          : 'unstaged';
    const diff = await DiffsService.File(
      this.session().repositoryId,
      {
        kind,
        from: '',
        to: '',
        path: selection.path,
        previousPath: selection.previousPath,
        force,
      },
      {
        contextLines: Number(this.settings.get('diffs.contextLines') || 3),
        ignoreWhitespace: this.settings.bool('diffs.ignoreWhitespace'),
      },
    ).catch(() => undefined);
    // A refresh may come after the selection moved on.
    if (this.session().statusSelection()?.path === selection.path) {
      this.diff.set(diff);
    }
  }

  protected select(entry: StatusEntry, area: StatusSelection['area']): void {
    this.force.set(false);
    this.session().statusSelection.set({
      path: entry.path,
      previousPath: entry.previousPath,
      area,
      status: entry.status,
    });
  }

  protected selectedPath(area: StatusSelection['area']): string {
    const selection = this.selection();
    return selection?.area === area ? selection.path : '';
  }

  protected async stage(entry: StatusEntry): Promise<void> {
    await this.operations.run('Stage', () =>
      WorkingCopyService.StageFiles(this.session().repositoryId, [entry.path]),
    );
  }

  protected async unstage(entry: StatusEntry): Promise<void> {
    await this.operations.run('Unstage', () =>
      WorkingCopyService.UnstageFiles(this.session().repositoryId, [entry.path]),
    );
  }

  protected async toggleSingle(entry: StatusEntry): Promise<void> {
    if (this.isStaged(entry)) {
      await this.unstage(entry);
    } else {
      await this.stage(entry);
    }
  }

  protected async stageAll(): Promise<void> {
    await this.operations.run('Stage all', () =>
      WorkingCopyService.StageAll(this.session().repositoryId),
    );
  }

  protected async unstageAll(): Promise<void> {
    await this.operations.run('Unstage all', () =>
      WorkingCopyService.UnstageAll(this.session().repositoryId),
    );
  }

  protected toggleSelected(event: Event): void {
    const target = event.target as HTMLElement;
    if (target.closest('input, textarea, button, select')) return;
    event.preventDefault();
    const selection = this.selection();
    if (!selection || selection.area === 'conflict') return;
    const entry = { path: selection.path } as StatusEntry;
    void (selection.area === 'staged' ? this.unstage(entry) : this.stage(entry));
  }

  protected discard(entry: StatusEntry): void {
    this.dialogs.show('discard', this.session().repositoryId, {
      paths: [entry.path],
    });
  }

  protected async acted(action: HunkAction): Promise<void> {
    const selection = this.selection();
    if (!selection) return;
    const id = this.session().repositoryId;
    const patch = {
      path: selection.path,
      hunk: action.hunk,
      lines: action.lines,
      status: selection.status,
    };
    switch (action.action) {
      case 'stage':
        await this.operations.run('Stage', () => WorkingCopyService.Stage(id, patch));
        break;
      case 'unstage':
        await this.operations.run('Unstage', () => WorkingCopyService.Unstage(id, patch));
        break;
      case 'discard': {
        // The one hunk of a new file is the whole file.
        const untracked = this.session()
          .workingCopy()
          .unstaged?.some((entry) => entry.path === patch.path && entry.status === 'untracked');
        if (untracked && !action.lines.length) {
          this.discard({ path: selection.path } as StatusEntry);
          break;
        }
        const kept = this.settings.bool('safety.stashBeforeDestructive')
          ? ' A safety copy is kept.'
          : '';
        const confirmed = await this.dialogs.confirm({
          title: action.lines.length ? 'Discard these lines?' : 'Discard this hunk?',
          message: `The change to ${selection.path} is thrown away.${kept}`,
          confirm: 'Discard',
          danger: true,
        });
        if (confirmed) {
          await this.actions.runUndoable(id, 'Discard', 'Discarded lines', () =>
            WorkingCopyService.Discard(id, patch),
          );
        }
        break;
      }
    }
  }
}
