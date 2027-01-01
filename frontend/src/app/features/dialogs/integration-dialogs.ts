import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { RebaseStep } from '@backend/domain';
import {
  Service as IntegrationService,
  type MergePlan,
  type RebasePlan,
  type ResetPlan,
} from '@backend/features/integration';
import { RepositoryActions } from '@core/commands/repository-actions';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';
import { shortHash } from '@shared/format';
import { plannedCommands } from './planned';

function referenceNames(sessions: SessionsStore, repositoryId: string): string[] {
  return (sessions.session(repositoryId).references().references ?? [])
    .filter((reference) => !reference.current)
    .map((reference) => reference.name);
}

/** Merge: what will be merged, whether it can fast-forward, and the options. */
@Component({
  selector: 'app-merge-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame [title]="'Merge into ' + (branch() || 'HEAD')" (closed)="dialogs.close()">
      <label class="field">
        <span class="field-label">Merge from</span>
        <input
          class="text-input"
          list="merge-sources"
          [ngModel]="source()"
          (ngModelChange)="source.set($event); inspect()"
          autofocus
        />
        <datalist id="merge-sources">
          @for (name of names(); track name) {
            <option [value]="name"></option>
          }
        </datalist>
      </label>
      @if (info(); as info) {
        <p class="muted">
          @if (info.upToDate) {
            Already up to date.
          } @else {
            {{ info.commits }} {{ info.commits === 1 ? 'commit' : 'commits' }},
            {{ info.files?.length ?? 0 }}
            {{ (info.files?.length ?? 0) === 1 ? 'file' : 'files' }}.
            {{ info.canFastForward ? 'It can fast-forward.' : 'A merge commit is needed.' }}
          }
        </p>
      }
      <label class="field">
        <span class="field-label">How</span>
        <select class="select" [ngModel]="mode()" (ngModelChange)="mode.set($event)">
          <option value="fastForward">Fast-forward when possible</option>
          <option value="noFastForward">Always create a merge commit</option>
          <option value="fastForwardOnly">Fast-forward only</option>
          <option value="squash">Squash into one change, not committed</option>
        </select>
      </label>
      <label class="check"
        ><input
          type="checkbox"
          class="checkbox"
          [ngModel]="noCommit()"
          (ngModelChange)="noCommit.set($event)"
        />
        Do not commit yet</label
      >
      <label class="field">
        <span class="field-label">Message (optional)</span>
        <input class="text-input" [ngModel]="message()" (ngModelChange)="message.set($event)" />
      </label>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button primary"
          [disabled]="!source().trim() || info()?.upToDate"
          (click)="merge()"
        >
          Merge
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    p {
      margin: 0;
    }
    .check {
      display: flex;
      align-items: center;
      gap: 8px;
    }
  `,
})
export class MergeDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly source = signal('');
  protected readonly mode = signal('fastForward');
  protected readonly noCommit = signal(false);
  protected readonly message = signal('');
  protected readonly info = signal<MergePlan | undefined>(undefined);
  protected readonly names = computed(() =>
    referenceNames(this.sessions, this.dialog().repositoryId),
  );
  protected readonly branch = computed(
    () => this.sessions.session(this.dialog().repositoryId).references().branch,
  );
  private timer: ReturnType<typeof setTimeout> | undefined;
  protected readonly plan = plannedCommands(() =>
    this.source().trim()
      ? IntegrationService.Merge(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  constructor() {
    queueMicrotask(() => {
      this.source.set(String(this.dialog().data['source'] ?? ''));
      this.inspect();
    });
  }

  private options() {
    return {
      source: this.source().trim(),
      mode: this.mode(),
      noCommit: this.noCommit(),
      message: this.message(),
    };
  }

  protected inspect(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(async () => {
      this.info.set(
        this.source().trim()
          ? await IntegrationService.PlanMerge(
              this.dialog().repositoryId,
              this.source().trim(),
            ).catch(() => undefined)
          : undefined,
      );
    }, 250);
  }

  protected async merge(): Promise<void> {
    this.dialogs.close();
    await this.operations.runOutcome('Merge', () =>
      IntegrationService.Merge(this.dialog().repositoryId, this.options(), false),
    );
  }
}

/** Rebase the current branch onto a branch or commit. */
@Component({
  selector: 'app-rebase-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame [title]="'Rebase ' + (branch() || 'HEAD')" (closed)="dialogs.close()">
      <label class="field">
        <span class="field-label">Onto</span>
        <input
          class="text-input"
          list="rebase-targets"
          [ngModel]="onto()"
          (ngModelChange)="onto.set($event); inspect()"
          autofocus
        />
        <datalist id="rebase-targets">
          @for (name of names(); track name) {
            <option [value]="name"></option>
          }
        </datalist>
      </label>
      @if (info(); as info) {
        <p [class.warning]="info.pushed > 0">
          {{ info.commits }}
          {{ info.commits === 1 ? 'commit is' : 'commits are' }} rewritten.
          @if (info.pushed > 0) {
            {{ info.pushed }} of them {{ info.pushed === 1 ? 'is' : 'are' }} already on a remote:
            pushing afterwards needs force with lease.
          }
        </p>
      }
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="autostash()"
            (ngModelChange)="autostash.set($event)"
          />
          Stash local changes first</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="rebaseMerges()"
            (ngModelChange)="rebaseMerges.set($event)"
          />
          Keep merges</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="updateRefs()"
            (ngModelChange)="updateRefs.set($event)"
          />
          Update dependent branches</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="interactive()">Interactive…</button>
        <span class="footer-note"></span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!onto().trim()" (click)="rebase()">
          Rebase
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    p {
      margin: 0;
    }
    .warning {
      color: var(--color-warning);
    }
    .checks {
      display: flex;
      flex-wrap: wrap;
      gap: 14px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class RebaseDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly onto = signal('');
  protected readonly autostash = signal(true);
  protected readonly rebaseMerges = signal(false);
  protected readonly updateRefs = signal(false);
  protected readonly info = signal<RebasePlan | undefined>(undefined);
  protected readonly names = computed(() =>
    referenceNames(this.sessions, this.dialog().repositoryId),
  );
  protected readonly branch = computed(
    () => this.sessions.session(this.dialog().repositoryId).references().branch,
  );
  private timer: ReturnType<typeof setTimeout> | undefined;
  protected readonly plan = plannedCommands(() =>
    this.onto().trim()
      ? IntegrationService.Rebase(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  constructor() {
    queueMicrotask(() => {
      this.onto.set(String(this.dialog().data['onto'] ?? ''));
      this.inspect();
    });
  }

  private options() {
    return {
      onto: this.onto().trim(),
      autostash: this.autostash(),
      rebaseMerges: this.rebaseMerges(),
      updateRefs: this.updateRefs(),
    };
  }

  protected inspect(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(async () => {
      this.info.set(
        this.onto().trim()
          ? await IntegrationService.PlanRebase(
              this.dialog().repositoryId,
              this.onto().trim(),
            ).catch(() => undefined)
          : undefined,
      );
    }, 250);
  }

  protected interactive(): void {
    this.dialogs.show('interactiveRebase', this.dialog().repositoryId, {
      base: this.onto().trim(),
    });
  }

  protected async rebase(): Promise<void> {
    this.dialogs.close();
    await this.operations.runOutcome('Rebase', () =>
      IntegrationService.Rebase(this.dialog().repositoryId, this.options(), false),
    );
  }
}

const ACTIONS = ['pick', 'reword', 'edit', 'squash', 'fixup', 'drop'];
const MAXIMUM_MESSAGE_ROWS = 8;
const ACTION_KEYS: Record<string, string> = {
  p: 'pick',
  r: 'reword',
  e: 'edit',
  s: 'squash',
  f: 'fixup',
  d: 'drop',
};

/** Interactive rebase (mockup 04): reorder, reword, edit, squash, fixup,
 * drop; autosquash; undo and redo inside the dialog. */
@Component({
  selector: 'app-interactive-rebase-dialog',
  imports: [DialogFrame, FormsModule],
  host: { '(keydown)': 'keydown($event)' },
  template: `
    <app-dialog-frame
      title="Interactive rebase"
      [subtitle]="
        'Commits after ' +
        (base() ? shortHash(base()) : 'the first commit') +
        ', oldest first. Drag or use Alt+Up and Alt+Down to reorder; P R E S F D set the action.'
      "
      [width]="820"
      (closed)="dialogs.close()"
    >
      <div class="steps">
        @for (step of steps(); track step.hash; let index = $index) {
          <div
            class="step"
            [class]="step.action"
            [class.selected]="selected() === index"
            [class.indented]="step.action === 'squash' || step.action === 'fixup'"
            draggable="true"
            (click)="selected.set(index)"
            (dragstart)="dragFrom = index"
            (dragover)="$event.preventDefault()"
            (drop)="drop(index)"
          >
            <span class="handle">⋮⋮</span>
            <select
              class="select action"
              [ngModel]="step.action"
              (ngModelChange)="setAction(index, $event)"
            >
              @for (action of actions; track action) {
                <option [value]="action">{{ action }}</option>
              }
            </select>
            <span class="hash">{{ shortHash(step.hash) }}</span>
            @if (step.action === 'reword' || step.action === 'squash') {
              <textarea
                class="text-area message"
                [rows]="messageRows(step.message)"
                [ngModel]="step.message"
                (ngModelChange)="setMessage(index, $event)"
                [placeholder]="
                  step.action === 'squash'
                    ? 'Combined message (empty: git combines them)'
                    : 'New message'
                "
              ></textarea>
            } @else {
              <span class="subject">{{ step.subject }}</span>
            }
            <span class="author">{{ step.author }}</span>
          </div>
        } @empty {
          <div class="muted">
            {{ loading() ? 'Loading…' : 'There is nothing to rebase.' }}
          </div>
        }
      </div>
      <div class="options">
        <label
          ><input type="checkbox" class="checkbox" [(ngModel)]="autostash" /> Stash first</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="autosquash()"
            (ngModelChange)="toggleAutosquash($event)"
          />
          Autosquash fixup! and squash! commits</label
        >
        <label
          ><input type="checkbox" class="checkbox" [(ngModel)]="keepEmpty" /> Keep empty
          commits</label
        >
      </div>
      <p class="summary" [class.warning]="pushed()">{{ summary() }}</p>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="reset()">Reset the list</button>
        <button type="button" class="button" [disabled]="!history.length" (click)="undo()">
          Undo
        </button>
        <button type="button" class="button" [disabled]="!future.length" (click)="redo()">
          Redo
        </button>
        <span class="footer-note"></span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!steps().length" (click)="start()">
          Start rebase
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .steps {
      display: flex;
      flex-direction: column;
      gap: 2px;
      max-height: 46vh;
      overflow: auto;
    }
    .step {
      display: flex;
      align-items: center;
      gap: 8px;
      min-height: 34px;
      padding: 0 8px;
      border-radius: var(--radius-sm);
    }
    .step.selected {
      background: var(--color-selection);
    }
    .step.indented {
      padding-left: 32px;
    }
    .step.drop .subject,
    .step.drop .hash {
      text-decoration: line-through;
      opacity: 0.5;
    }
    .handle {
      color: var(--color-text-subtle);
      cursor: grab;
    }
    .action {
      width: 92px;
      height: 26px;
    }
    .reword .action,
    .edit .action {
      color: var(--color-info);
    }
    .squash .action,
    .fixup .action {
      color: var(--color-accent);
    }
    .drop .action {
      color: var(--color-danger);
    }
    .hash {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      color: var(--color-text-subtle);
    }
    .subject {
      flex: 1;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      color: var(--color-text-strong);
    }
    .message {
      flex: 1;
      min-height: 26px;
      margin: 4px 0;
      padding: 3px 8px;
      resize: none;
    }
    .author {
      width: 120px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      color: var(--color-text-muted);
    }
    .options {
      display: flex;
      gap: 16px;
    }
    .options label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .summary {
      margin: 0;
      color: var(--color-text-muted);
    }
    .warning {
      color: var(--color-warning);
    }
  `,
})
export class InteractiveRebaseDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected readonly actions = ACTIONS;
  protected readonly shortHash = shortHash;
  protected readonly steps = signal<RebaseStep[]>([]);
  protected readonly selected = signal(0);
  protected readonly loading = signal(true);
  protected readonly autosquash = signal(false);
  protected readonly pushed = signal(0);
  protected autostash = true;
  protected keepEmpty = false;
  protected history: RebaseStep[][] = [];
  protected future: RebaseStep[][] = [];
  protected dragFrom = -1;
  private original: RebaseStep[] = [];

  protected readonly base = computed(() => String(this.dialog().data['base'] ?? ''));

  protected readonly summary = computed(() => {
    const kept = this.steps().filter(
      (step) => step.action !== 'drop' && step.action !== 'squash' && step.action !== 'fixup',
    ).length;
    const pushed = this.pushed();
    return (
      `${this.steps().length} commits become ${kept}.` +
      (pushed ? ` ${pushed} of them are on a remote already: a force push will be needed.` : '')
    );
  });

  constructor() {
    queueMicrotask(() => void this.load());
  }

  private async load(): Promise<void> {
    const id = this.dialog().repositoryId;
    const steps =
      (await this.operations.run('Read commits', () =>
        IntegrationService.Steps(id, this.base(), this.autosquash()),
      )) ?? [];
    this.original = steps.map((step) => ({
      ...step,
      message: step.action === 'squash' ? '' : step.message,
    }));
    this.steps.set(this.original.map((step) => ({ ...step })));
    this.loading.set(false);
    if (this.base()) {
      const plan = await IntegrationService.PlanRebase(id, this.base()).catch(() => undefined);
      this.pushed.set(plan?.pushed ?? 0);
    }
  }

  private change(next: RebaseStep[]): void {
    this.history.push(this.steps());
    this.future = [];
    this.steps.set(next);
  }

  protected setAction(index: number, action: string): void {
    this.change(
      this.steps().map((step, position) =>
        position === index
          ? {
              ...step,
              action,
              message: action === 'reword' ? step.message : action === 'squash' ? '' : step.message,
            }
          : step,
      ),
    );
  }

  /** A message shows all its lines, up to a point: then it scrolls. */
  protected messageRows(message: string): number {
    return Math.min(MAXIMUM_MESSAGE_ROWS, message.trimEnd().split('\n').length);
  }

  protected setMessage(index: number, message: string): void {
    this.steps.set(
      this.steps().map((step, position) => (position === index ? { ...step, message } : step)),
    );
  }

  protected drop(index: number): void {
    if (this.dragFrom < 0 || this.dragFrom === index) return;
    const steps = [...this.steps()];
    const [moved] = steps.splice(this.dragFrom, 1);
    steps.splice(index, 0, moved);
    this.change(steps);
    this.selected.set(index);
    this.dragFrom = -1;
  }

  protected keydown(event: KeyboardEvent): void {
    const target = event.target as HTMLElement;
    if (['INPUT', 'SELECT', 'TEXTAREA'].includes(target.tagName)) return;
    const index = this.selected();
    if (event.altKey && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
      event.preventDefault();
      const other = event.key === 'ArrowUp' ? index - 1 : index + 1;
      if (other < 0 || other >= this.steps().length) return;
      const steps = [...this.steps()];
      [steps[index], steps[other]] = [steps[other], steps[index]];
      this.change(steps);
      this.selected.set(other);
    } else if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      event.preventDefault();
      this.selected.set(
        Math.max(0, Math.min(this.steps().length - 1, index + (event.key === 'ArrowUp' ? -1 : 1))),
      );
    } else if (ACTION_KEYS[event.key.toLowerCase()] && !event.metaKey && !event.ctrlKey) {
      this.setAction(index, ACTION_KEYS[event.key.toLowerCase()]);
    } else if (event.key === 'z' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      if (event.shiftKey) this.redo();
      else this.undo();
    }
  }

  protected undo(): void {
    const previous = this.history.pop();
    if (previous) {
      this.future.push(this.steps());
      this.steps.set(previous);
    }
  }

  protected redo(): void {
    const next = this.future.pop();
    if (next) {
      this.history.push(this.steps());
      this.steps.set(next);
    }
  }

  protected reset(): void {
    this.change(this.original.map((step) => ({ ...step })));
  }

  protected async toggleAutosquash(value: boolean): Promise<void> {
    this.autosquash.set(value);
    await this.load();
  }

  protected async start(): Promise<void> {
    const id = this.dialog().repositoryId;
    this.dialogs.close();
    await this.operations.runOutcome('Interactive rebase', () =>
      IntegrationService.RebaseInteractively(
        id,
        {
          base: this.base(),
          autostash: this.autostash,
          keepEmpty: this.keepEmpty,
          updateRefs: false,
        },
        this.steps(),
        false,
      ),
    );
  }
}

/** Cherry-pick or revert one or several commits, with their options. */
@Component({
  selector: 'app-pick-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      [title]="revert() ? 'Revert' : 'Cherry-pick'"
      [subtitle]="
        commits().length +
        (commits().length === 1 ? ' commit' : ' commits') +
        (revert()
          ? ' undone by new commits'
          : ' applied onto ' + (branch() || 'HEAD') + ', in order')
      "
      (closed)="dialogs.close()"
    >
      <div class="commits">
        @for (hash of commits(); track hash) {
          <code>{{ shortHash(hash) }} {{ subject(hash) }}</code>
        }
      </div>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="noCommit()"
            (ngModelChange)="noCommit.set($event)"
          />
          Do not commit</label
        >
        @if (!revert()) {
          <label
            ><input
              type="checkbox"
              class="checkbox"
              [ngModel]="recordOrigin()"
              (ngModelChange)="recordOrigin.set($event)"
            />
            Add "(cherry picked from …)"</label
          >
        }
        @if (merge()) {
          <label
            >Parent
            <input
              class="text-input parent"
              type="number"
              min="1"
              [ngModel]="mainline()"
              (ngModelChange)="mainline.set(+$event)"
          /></label>
        }
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" (click)="run()">
          {{ revert() ? 'Revert' : 'Cherry-pick' }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .commits {
      display: flex;
      flex-direction: column;
      gap: 2px;
      max-height: 160px;
      overflow: auto;
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
    .checks {
      display: flex;
      gap: 16px;
      align-items: center;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .parent {
      width: 60px;
      height: 26px;
    }
  `,
})
export class PickDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly shortHash = shortHash;
  protected readonly commits = computed(() => (this.dialog().data['commits'] as string[]) ?? []);
  protected readonly revert = computed(() => this.dialog().data['mode'] === 'revert');
  protected readonly branch = computed(() => this.session().references().branch);
  protected readonly merge = computed(() =>
    this.commits().some((hash) => (this.session().row(hash)?.parents?.length ?? 0) > 1),
  );
  protected readonly noCommit = signal(false);
  protected readonly recordOrigin = signal(false);
  protected readonly mainline = signal(1);
  protected readonly plan = plannedCommands(() => this.call(true));

  private session() {
    return this.sessions.session(this.dialog().repositoryId);
  }

  protected subject(hash: string): string {
    return this.session().row(hash)?.subject ?? '';
  }

  private call(preview: boolean) {
    const options = {
      commits: this.commits(),
      noCommit: this.noCommit(),
      recordOrigin: this.recordOrigin(),
      mainline: this.merge() ? this.mainline() : 0,
    };
    return this.revert()
      ? IntegrationService.Revert(this.dialog().repositoryId, options, preview)
      : IntegrationService.CherryPick(this.dialog().repositoryId, options, preview);
  }

  protected async run(): Promise<void> {
    this.dialogs.close();
    await this.operations.runOutcome(this.revert() ? 'Revert' : 'Cherry-pick', () =>
      this.call(false),
    );
  }
}

/** Reset the current branch to a commit, saying what each mode does. Hard
 * names what will be lost and keeps a safety stash. */
@Component({
  selector: 'app-reset-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      [title]="'Reset ' + (branch() || 'HEAD') + ' to ' + shortHash(commit())"
      (closed)="dialogs.close()"
    >
      <div class="modes">
        <label
          ><input
            type="radio"
            name="mode"
            value="soft"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          <strong>Soft</strong>
          <span class="muted">Keep every change, staged.</span></label
        >
        <label
          ><input
            type="radio"
            name="mode"
            value="mixed"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          <strong>Mixed</strong>
          <span class="muted">Keep every change, unstaged.</span></label
        >
        <label
          ><input
            type="radio"
            name="mode"
            value="hard"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          <strong>Hard</strong>
          <span class="muted">Discard every change. A safety stash is kept.</span></label
        >
      </div>
      @if (mode() === 'hard' && info(); as info) {
        @if (info.lostCommits?.length || info.lostFiles?.length) {
          <div class="lost">
            @for (commit of info.lostCommits; track commit) {
              <code>Commit only reachable from here: {{ commit }}</code>
            }
            @for (file of info.lostFiles; track file) {
              <code>Changed file: {{ file }}</code>
            }
          </div>
        }
      }
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button"
          [class.danger]="mode() === 'hard'"
          [class.primary]="mode() !== 'hard'"
          (click)="reset()"
        >
          Reset
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .modes {
      display: flex;
      flex-direction: column;
      gap: 8px;
    }
    .modes label {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    .lost {
      display: flex;
      flex-direction: column;
      gap: 2px;
      max-height: 160px;
      overflow: auto;
      padding: 8px;
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-danger) 10%, transparent);
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
  `,
})
export class ResetDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly shortHash = shortHash;
  protected readonly commit = computed(() => String(this.dialog().data['commit'] ?? ''));
  protected readonly branch = computed(
    () => this.sessions.session(this.dialog().repositoryId).references().branch,
  );
  protected readonly mode = signal('mixed');
  protected readonly info = signal<ResetPlan | undefined>(undefined);
  protected readonly plan = plannedCommands(() =>
    IntegrationService.Reset(this.dialog().repositoryId, this.commit(), this.mode(), true),
  );

  constructor() {
    queueMicrotask(() => {
      this.mode.set(String(this.dialog().data['mode'] ?? 'mixed'));
      void IntegrationService.PlanReset(this.dialog().repositoryId, this.commit()).then((plan) =>
        this.info.set(plan),
      );
    });
  }

  protected async reset(): Promise<void> {
    this.dialogs.close();
    const id = this.dialog().repositoryId;
    const commit = this.commit();
    const mode = this.mode();
    await this.actions.runUndoable(id, 'Reset', 'Hard reset', () =>
      IntegrationService.Reset(id, commit, mode, false),
    );
  }
}
