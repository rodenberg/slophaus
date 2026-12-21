import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Blame, Commit } from '@backend/domain';
import { Service as BlameService } from '@backend/features/blame';
import { Service as HistoryService } from '@backend/features/history';
import { OperationsStore } from '@core/operations/operations-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { Avatar } from '@shared/avatar';
import { commitDate, shortAge, shortHash } from '@shared/format';
import { Icon } from '@shared/icon';

const AGE_STEPS = 8;

/**
 * Blame and file history (mockup 09): each block of lines with its commit,
 * subject, author and age, colored by age; the file's history on the right.
 * Selecting a commit there moves the whole view to that version.
 */
@Component({
  selector: 'app-blame-view',
  imports: [FormsModule, Avatar, Icon],
  template: `
    @if (session().blameTarget(); as target) {
      <div class="header">
        <button type="button" class="button small" (click)="back()">
          <app-icon name="arrowLeft" [size]="13" /> Back
        </button>
        <span class="path">{{ target.path }}</span>
        <span class="muted"
          >at {{ target.commit ? shortHash(target.commit) : 'the working copy' }}</span
        >
        <span class="space"></span>
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="ignoreWhitespace()"
            (ngModelChange)="ignoreWhitespace.set($event)"
          />
          Ignore whitespace</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="detectMoves()"
            (ngModelChange)="detectMoves.set($event)"
          />
          Detect moved lines</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="ignoreRevisions()"
            (ngModelChange)="ignoreRevisions.set($event)"
          />
          .git-blame-ignore-revs</label
        >
      </div>
      <div class="body">
        <div class="code blame">
          @for (row of rows(); track $index) {
            <div
              class="line"
              [class.first]="row.first"
              [class.selected]="row.block?.commit === focus()"
            >
              <span
                class="gutter"
                [style.border-left-color]="row.color"
                (click)="row.block && focus.set(row.block.commit)"
              >
                @if (row.first && row.block) {
                  <span class="who">{{ shortHash(row.block.commit) }} {{ row.block.author }}</span>
                  <span class="age">{{ shortAge(row.block.authoredAt) }}</span>
                }
              </span>
              <span class="number">{{ $index + 1 }}</span>
              <span class="text">{{ row.text || ' ' }}</span>
            </div>
          } @empty {
            <div class="empty">
              {{ loading() ? 'Reading…' : 'Nothing to blame.' }}
            </div>
          }
        </div>
        <div class="history">
          <div class="section-title">File history</div>
          @if (focused(); as block) {
            <div class="focus">
              <strong>{{ block.subject }}</strong>
              <span class="muted">{{ block.author }} · {{ shortHash(block.commit) }}</span>
              <div class="focus-actions">
                <button
                  type="button"
                  class="button small"
                  (click)="session().showCommit(block.commit)"
                >
                  Show commit
                </button>
                <button type="button" class="button small" (click)="blamePrevious(block.commit)">
                  Blame the previous version
                </button>
              </div>
            </div>
          }
          @for (commit of history(); track commit.hash) {
            <button
              type="button"
              class="commit"
              [class.selected]="commit.hash === target.commit"
              (click)="moveTo(commit.hash)"
            >
              <app-avatar [name]="commit.author.name" [size]="16" />
              <span class="subject">{{ commit.subject }}</span>
              <span class="muted">{{ commitDate(commit.authoredAt) }}</span>
            </button>
          }
        </div>
      </div>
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
      gap: 10px;
      padding: 8px 12px;
      border-bottom: 1px solid var(--color-border);
    }
    .header label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .path {
      color: var(--color-text-strong);
      font-family: var(--font-mono);
    }
    .space {
      flex: 1;
    }
    .body {
      display: grid;
      flex: 1;
      grid-template-columns: 1fr 320px;
      min-height: 0;
    }
    .blame {
      min-height: 0;
      overflow: auto;
      line-height: 20px;
    }
    .line {
      display: flex;
      white-space: pre;
    }
    .line.first {
      border-top: 1px solid var(--color-border);
    }
    .line.selected {
      background: var(--color-selection);
    }
    .gutter {
      display: flex;
      flex: none;
      justify-content: space-between;
      width: 260px;
      padding: 0 8px;
      overflow: hidden;
      border-left: 4px solid transparent;
      color: var(--color-text-muted);
      font-family: var(--font-sans);
      font-size: var(--text-xs);
      cursor: pointer;
    }
    .who {
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .age {
      color: var(--color-text-subtle);
    }
    .number {
      flex: none;
      width: 44px;
      padding-right: 10px;
      color: var(--color-text-subtle);
      text-align: right;
    }
    .text {
      user-select: text;
    }
    .history {
      display: flex;
      flex-direction: column;
      gap: 2px;
      padding: 10px;
      overflow-y: auto;
      border-left: 1px solid var(--color-border);
    }
    .focus {
      display: flex;
      flex-direction: column;
      gap: 4px;
      margin: 6px 0 10px;
      padding: 10px;
      border-radius: var(--radius-md);
      background: var(--color-surface);
    }
    .focus-actions {
      display: flex;
      gap: 6px;
    }
    .commit {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 30px;
      padding: 0 8px;
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .commit.selected {
      background: var(--color-selection);
    }
    .subject {
      flex: 1;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .empty {
      padding: 24px;
      color: var(--color-text-subtle);
    }
  `,
})
export class BlameView {
  readonly session = input.required<RepositorySession>();
  private readonly operations = inject(OperationsStore);
  protected readonly blame = signal<Blame | undefined>(undefined);
  protected readonly history = signal<Commit[]>([]);
  protected readonly loading = signal(false);
  protected readonly ignoreWhitespace = signal(false);
  protected readonly detectMoves = signal(false);
  protected readonly ignoreRevisions = signal(true);
  protected readonly focus = signal('');
  protected readonly shortHash = shortHash;
  protected readonly shortAge = shortAge;
  protected readonly commitDate = commitDate;

  protected readonly focused = computed(() =>
    this.blame()?.blocks?.find((block) => block.commit === this.focus()),
  );

  /** Lines with their block, the first line of a block marked, colored by age. */
  protected readonly rows = computed(() => {
    const blame = this.blame();
    if (!blame) return [];
    const blocks = blame.blocks ?? [];
    const times = blocks.map((block) => block.authoredAt).filter(Boolean);
    const oldest = Math.min(...times);
    const newest = Math.max(...times);
    const byLine = new Map<number, (typeof blocks)[number]>();
    for (const block of blocks) {
      for (let line = block.startLine; line < block.startLine + block.lineCount; line++)
        byLine.set(line, block);
    }
    return (blame.lines ?? []).map((text, index) => {
      const block = byLine.get(index + 1);
      const step =
        block && newest > oldest
          ? Math.round(((block.authoredAt - oldest) / (newest - oldest)) * (AGE_STEPS - 1))
          : AGE_STEPS - 1;
      return {
        text,
        block,
        first: !!block && block.startLine === index + 1,
        color: `color-mix(in srgb, var(--color-accent) ${15 + step * 12}%, transparent)`,
      };
    });
  });

  constructor() {
    effect(() => {
      const target = this.session().blameTarget();
      const options = {
        ignoreWhitespace: this.ignoreWhitespace(),
        detectMoves: this.detectMoves(),
        ignoreRevisions: this.ignoreRevisions(),
      };
      if (target) void this.load(target.path, target.commit, options);
    });
  }

  private async load(
    path: string,
    commit: string,
    options: {
      ignoreWhitespace: boolean;
      detectMoves: boolean;
      ignoreRevisions: boolean;
    },
  ): Promise<void> {
    const id = this.session().repositoryId;
    this.loading.set(true);
    const [blame, history] = await Promise.all([
      this.operations.run('Blame', () => BlameService.Blame(id, path, commit, options)),
      HistoryService.FileHistory(id, path, commit || 'HEAD').catch(() => []),
    ]);
    this.loading.set(false);
    this.blame.set(blame);
    if (!commit || this.history().length === 0) this.history.set(history ?? []);
  }

  protected moveTo(hash: string): void {
    const target = this.session().blameTarget();
    if (target) this.session().blameTarget.set({ ...target, commit: hash });
  }

  protected async blamePrevious(hash: string): Promise<void> {
    const previous = await this.operations.run('Previous version', () =>
      BlameService.PreviousRevision(this.session().repositoryId, hash),
    );
    if (previous) this.moveTo(previous);
  }

  protected back(): void {
    const target = this.session().blameTarget();
    this.session().view.set(target?.returnTo ?? 'history');
  }
}
