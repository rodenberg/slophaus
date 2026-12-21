import { Component, computed, effect, inject, input, signal } from '@angular/core';
import type { FileChange, StashContents } from '@backend/domain';
import { Service as DiffsService } from '@backend/features/diffs';
import { Service as StashesService } from '@backend/features/stashes';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession } from '@core/workspace/repository-session';
import { DiffView } from '@shared/diff/diff-view';
import { ago, fileName, folderName } from '@shared/format';
import { StatusLetter } from '@shared/status-letter';

type Group = 'stashStaged' | 'stashUnstaged' | 'stashUntracked';

/** A stash: header with Apply, Pop, Branch and Delete, its files in three
 * groups, and whether applying now would conflict (mockup 07). */
@Component({
  selector: 'app-stash-view',
  imports: [DiffView, StatusLetter],
  template: `
    @if (stash(); as stash) {
      <div class="header">
        <div class="title">
          <h3>{{ stash.message || stash.name }}</h3>
          <span class="muted"
            >{{ stash.name }} · on {{ stash.branch }} · {{ ago(stash.createdAt) }}</span
          >
        </div>
        <button type="button" class="button" (click)="apply()">Apply</button>
        <button type="button" class="button primary" (click)="pop()">Pop</button>
        <button type="button" class="button" (click)="branch()">Branch from stash</button>
        <button type="button" class="button danger" (click)="drop()">Delete</button>
      </div>
      <div class="body">
        <div class="files">
          @for (group of groups; track group.id) {
            @let files = filesOf(group.id);
            @if (files.length) {
              <div class="section-title group">
                {{ group.title }} <span class="muted">{{ files.length }}</span>
              </div>
              @for (file of files; track file.path) {
                <button
                  type="button"
                  class="file"
                  [class.selected]="selected()?.path === file.path && selectedGroup() === group.id"
                  (click)="select(group.id, file)"
                >
                  <app-status-letter
                    [status]="group.id === 'stashUntracked' ? 'untracked' : file.status"
                  />
                  <span class="name">{{ fileName(file.path) }}</span>
                  <span class="folder">{{ folderName(file.path) }}</span>
                  <span class="additions">+{{ file.additions }}</span>
                  <span class="deletions">−{{ file.deletions }}</span>
                </button>
              }
            }
          }
          <div class="foot" [class.warning]="contents() && !contents()!.appliesClean">
            {{
              contents()
                ? contents()!.appliesClean
                  ? 'Applies cleanly to the working copy.'
                  : 'Some of these files are changed locally: applying may conflict.'
                : ''
            }}
          </div>
        </div>
        <app-diff-view
          [change]="diff()"
          [mode]="preferences.diffMode()"
          [fontSize]="preferences.codeFontSize()"
          [actions]="[]"
        />
      </div>
    } @else {
      <div class="empty">No stash selected.</div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-background);
    }
    .header {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 12px 14px;
      border-bottom: 1px solid var(--color-border);
    }
    .title {
      flex: 1;
    }
    h3 {
      margin: 0 0 2px;
      color: var(--color-text-strong);
    }
    .body {
      display: grid;
      flex: 1;
      grid-template-columns: minmax(260px, 36%) 1fr;
      min-height: 0;
    }
    .files {
      display: flex;
      flex-direction: column;
      padding: 6px;
      overflow-y: auto;
      border-right: 1px solid var(--color-border);
    }
    .group {
      padding: 10px 8px 4px;
    }
    .file {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 28px;
      padding: 0 8px;
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .file.selected {
      background: var(--color-selection);
    }
    .name {
      color: var(--color-text-strong);
    }
    .folder {
      flex: 1;
      overflow: hidden;
      color: var(--color-text-subtle);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .foot {
      margin-top: auto;
      padding: 10px 8px;
      color: var(--color-success);
      font-size: var(--text-sm);
    }
    .foot.warning {
      color: var(--color-warning);
    }
    .empty {
      padding: 24px;
      color: var(--color-text-subtle);
    }
  `,
})
export class StashView {
  readonly session = input.required<RepositorySession>();
  protected readonly preferences = inject(ViewPreferences);
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  protected readonly ago = ago;
  protected readonly fileName = fileName;
  protected readonly folderName = folderName;
  protected readonly groups: { id: Group; title: string }[] = [
    { id: 'stashStaged', title: 'Staged' },
    { id: 'stashUnstaged', title: 'Unstaged' },
    { id: 'stashUntracked', title: 'Untracked' },
  ];
  protected readonly contents = signal<StashContents | undefined>(undefined);
  protected readonly selected = signal<FileChange | undefined>(undefined);
  protected readonly selectedGroup = signal<Group>('stashUnstaged');
  protected readonly diff = signal<FileChange | undefined>(undefined);

  protected readonly stash = computed(() =>
    this.session()
      .stashes()
      .find((stash) => stash.index === this.session().selectedStash()),
  );

  constructor() {
    effect(() => {
      const stash = this.stash();
      if (stash) void this.load(stash.index);
    });
  }

  private async load(index: number): Promise<void> {
    const contents = await StashesService.Contents(this.session().repositoryId, index).catch(
      () => undefined,
    );
    this.contents.set(contents);
    const first = this.groups
      .map((group) => ({ group: group.id, file: this.filesOf(group.id)[0] }))
      .find((entry) => entry.file);
    if (first) this.select(first.group, first.file);
    else this.diff.set(undefined);
  }

  protected filesOf(group: Group): FileChange[] {
    const contents = this.contents();
    if (!contents) return [];
    return (
      (group === 'stashStaged'
        ? contents.staged
        : group === 'stashUnstaged'
          ? contents.unstaged
          : contents.untracked) ?? []
    );
  }

  protected async select(group: Group, file: FileChange): Promise<void> {
    this.selected.set(file);
    this.selectedGroup.set(group);
    const stash = this.stash();
    if (!stash) return;
    this.diff.set(
      await DiffsService.File(
        this.session().repositoryId,
        {
          kind: group,
          from: stash.commit,
          to: '',
          path: file.path,
          previousPath: file.previousPath,
          force: false,
        },
        { contextLines: 3, ignoreWhitespace: false },
      ).catch(() => undefined),
    );
  }

  protected async apply(): Promise<void> {
    await this.operations.runOutcome('Apply stash', () =>
      StashesService.Apply(this.session().repositoryId, this.session().selectedStash(), true),
    );
  }

  protected async pop(): Promise<void> {
    const outcome = await this.operations.runOutcome('Pop stash', () =>
      StashesService.Pop(this.session().repositoryId, this.session().selectedStash(), true),
    );
    if (outcome) this.session().view.set('status');
  }

  protected async branch(): Promise<void> {
    const name = await this.dialogs.ask({
      title: 'Branch from stash',
      label: 'Branch name',
      value: '',
      confirm: 'Create branch',
    });
    if (name)
      await this.operations.runOutcome('Branch from stash', () =>
        StashesService.Branch(
          this.session().repositoryId,
          this.session().selectedStash(),
          name.trim(),
        ),
      );
  }

  protected async drop(): Promise<void> {
    const stash = this.stash();
    if (!stash) return;
    const confirmed = await this.dialogs.confirm({
      title: 'Delete this stash?',
      message: `"${stash.message}" can be recovered for the safety period.`,
      confirm: 'Delete',
      danger: true,
    });
    if (confirmed) {
      await this.operations.runOutcome('Delete stash', () =>
        StashesService.Drop(this.session().repositoryId, stash.index),
      );
      this.session().view.set('history');
    }
  }
}
