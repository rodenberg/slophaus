import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { CommitDetails, FileChange } from '@backend/domain';
import { Service as DiffsService } from '@backend/features/diffs';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as HistoryService } from '@backend/features/history';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession } from '@core/workspace/repository-session';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { Avatar } from '@shared/avatar';
import { DiffView, type HunkAction } from '@shared/diff/diff-view';
import { fileName, folderName, longDate, ago, shortHash } from '@shared/format';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { ReferenceLabel } from '@shared/reference-label';
import { StatusLetter } from '@shared/status-letter';
import { linkify, type TextPiece } from './issue-links';
import { SettingsStore } from '@core/settings/settings-store';

/**
 * The details of the selected commit, or of two selected commits: message,
 * hash, parents, author, dates, signature, the changed files and the diff of
 * the selected file (section 6.8).
 */
@Component({
  selector: 'app-commit-details',
  imports: [Avatar, DiffView, Icon, IconButton, StatusLetter, ReferenceLabel],
  templateUrl: './commit-details.html',
  styleUrl: './commit-details.css',
})
export class CommitDetailsView {
  readonly session = input.required<RepositorySession>();
  readonly hashes = input.required<string[]>();
  protected readonly preferences = inject(ViewPreferences);
  private readonly operations = inject(OperationsStore);
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly workspace = inject(WorkspaceStore);
  private readonly settings = inject(SettingsStore);

  protected readonly details = signal<CommitDetails | undefined>(undefined);
  protected readonly files = signal<FileChange[]>([]);
  protected readonly selectedFile = signal<FileChange | undefined>(undefined);
  protected readonly diff = signal<FileChange | undefined>(undefined);
  protected readonly parentIndex = signal(0);
  protected readonly contained = signal<string[] | undefined>(undefined);
  protected readonly force = signal(false);
  protected readonly shortHash = shortHash;
  protected readonly fileName = fileName;
  protected readonly folderName = folderName;
  protected readonly longDate = longDate;
  protected readonly ago = ago;

  /** The range a diff spans: a commit against its parent, or two commits. */
  protected readonly range = computed(() => {
    const hashes = this.hashes();
    const details = this.details();
    if (hashes.length >= 2) {
      const order = this.session()
        .graphNodes()
        .map((node) => node.hash);
      const sorted = [...hashes].sort(
        (first, second) => order.indexOf(second) - order.indexOf(first),
      );
      return { from: sorted[0], to: sorted[sorted.length - 1] };
    }
    const parents = details?.parents ?? [];
    return { from: parents[this.parentIndex()] ?? '', to: hashes[0] };
  });

  protected readonly message = computed<TextPiece[]>(() => {
    const details = this.details();
    let patterns: { pattern: string; url: string }[] = [];
    try {
      patterns = JSON.parse(this.settings.get('links.patterns') || '[]');
    } catch {
      patterns = [];
    }
    return linkify(details?.body ?? '', patterns);
  });

  constructor() {
    effect(() => {
      const hashes = this.hashes();
      const parent = this.parentIndex();
      void this.load(hashes, parent);
    });
    effect(() => {
      const file = this.selectedFile();
      const range = this.range();
      const force = this.force();
      void this.loadDiff(file, range, force);
    });
  }

  private async load(hashes: string[], parent: number): Promise<void> {
    const id = this.session().repositoryId;
    this.contained.set(undefined);
    if (hashes.length === 1) {
      const details = await this.operations.run('Read commit', () =>
        HistoryService.Details(id, hashes[0], parent),
      );
      this.details.set(details);
      this.files.set(details?.files ?? []);
    } else {
      this.details.set(undefined);
      const range = this.range();
      this.files.set(
        (await this.operations.run('Compare', () =>
          DiffsService.Changes(id, {
            kind: 'between',
            from: range.from,
            to: range.to,
            path: '',
            previousPath: '',
            force: false,
          }),
        )) ?? [],
      );
    }
    const files = this.files();
    const kept = files.find((file) => file.path === this.selectedFile()?.path);
    this.selectedFile.set(kept ?? files[0]);
  }

  private async loadDiff(
    file: FileChange | undefined,
    range: { from: string; to: string },
    force: boolean,
  ): Promise<void> {
    if (!file) {
      this.diff.set(undefined);
      return;
    }
    const id = this.session().repositoryId;
    const diff = await DiffsService.File(
      id,
      {
        kind: 'commit',
        from: range.from,
        to: range.to,
        path: file.path,
        previousPath: file.previousPath,
        force,
      },
      {
        contextLines: Number(this.settings.get('diffs.contextLines') || 3),
        ignoreWhitespace: this.settings.bool('diffs.ignoreWhitespace'),
      },
    ).catch(() => undefined);
    this.diff.set(diff);
  }

  protected selectFile(file: FileChange): void {
    this.force.set(false);
    this.selectedFile.set(file);
  }

  protected async loadContained(): Promise<void> {
    const id = this.session().repositoryId;
    this.contained.set(
      (await HistoryService.Containing(id, this.hashes()[0]).catch(() => [])) ?? [],
    );
  }

  protected showParent(hash: string): void {
    this.session().selectedCommits.set([hash]);
  }

  protected blame(file: FileChange): void {
    this.session().blameTarget.set({
      path: file.path,
      commit: this.range().to,
      returnTo: 'history',
    });
    this.session().view.set('blame');
  }

  protected async reverse(action: HunkAction): Promise<void> {
    const file = this.selectedFile();
    if (!file) return;
    const id = this.session().repositoryId;
    await this.operations.run('Reverse', () =>
      WorkingCopyService.Reverse(id, {
        path: file.path,
        hunk: action.hunk,
        lines: action.lines,
        status: '',
      }),
    );
  }

  protected fileMenu(event: MouseEvent, file: FileChange): void {
    const id = this.session().repositoryId;
    const range = this.range();
    const repository = this.workspace.active();
    this.contextMenu.open(event, [
      {
        title: 'Blame this version',
        icon: 'blame',
        run: () => this.blame(file),
      },
      {
        title: 'File history',
        icon: 'history',
        run: () => {
          this.session().blameTarget.set({
            path: file.path,
            commit: range.to,
            returnTo: 'history',
          });
          this.session().view.set('blame');
        },
      },
      {
        title: `Reset file to ${shortHash(range.to)}`,
        icon: 'rewind',
        run: () =>
          void this.operations.runOutcome('Reset file', () =>
            WorkingCopyService.ResetFile(id, file.path, range.to, false),
          ),
      },
      {
        title: 'Copy path',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(file.path),
      },
      {
        title: 'Show in ' + FILE_MANAGER,
        icon: 'finder',
        disabled: !repository,
        run: () => void EditorsService.RevealFile(repository!.path + '/' + file.path),
      },
    ]);
  }
}
