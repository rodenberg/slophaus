import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Service as GitFlowService } from '@backend/features/gitflow';
import { RepositoryActions } from '@core/commands/repository-actions';
import { OperationsStore } from '@core/operations/operations-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { shortHash } from '@shared/format';
import { Icon } from '@shared/icon';

const TITLES: Record<string, string> = {
  merge: 'Merging',
  rebase: 'Rebasing',
  cherryPick: 'Cherry-picking',
  revert: 'Reverting',
  bisect: 'Bisecting',
  applyMailbox: 'Applying patches',
};

/**
 * While a merge, rebase, cherry-pick or revert is unfinished: what is
 * happening, how far it is, and Continue, Skip and Abort (section 6.19).
 * A sequence started in a terminal shows the same way.
 */
@Component({
  selector: 'app-sequence-banner',
  imports: [Icon],
  template: `
    @if (sequence(); as sequence) {
      <div class="banner" [class.ready]="ready()">
        <app-icon [name]="ready() ? 'passed' : 'warning'" [size]="18" />
        <div class="text">
          <strong>{{ title() }}</strong>
          <span>{{ detail() }}</span>
        </div>
        @if (sequence.canSkip) {
          <button type="button" class="button small" (click)="actions.skipSequence()">Skip</button>
        }
        <button type="button" class="button small" (click)="actions.abortSequence()">Abort</button>
        <button
          type="button"
          class="button small primary"
          [disabled]="!ready()"
          (click)="actions.continueSequence()"
          title="Continue"
        >
          Continue
        </button>
      </div>
    } @else if (flowPending()) {
      <div class="banner ready">
        <app-icon name="gitFlow" [size]="18" />
        <div class="text">
          <strong>{{ flowPending() }} is waiting</strong>
          <span>The merge is done. Finish the remaining git flow steps.</span>
        </div>
        <button type="button" class="button small primary" (click)="resume()">Finish</button>
      </div>
    }
  `,
  styles: `
    .banner {
      display: flex;
      align-items: center;
      gap: 12px;
      padding: 10px 14px;
      border: 1px solid color-mix(in srgb, var(--color-warning) 50%, transparent);
      border-radius: var(--radius-lg);
      background: color-mix(in srgb, var(--color-warning) 12%, var(--color-background));
      color: var(--color-warning);
    }
    .banner.ready {
      border-color: color-mix(in srgb, var(--color-success) 50%, transparent);
      background: color-mix(in srgb, var(--color-success) 10%, var(--color-background));
      color: var(--color-success);
    }
    .text {
      display: flex;
      flex: 1;
      flex-direction: column;
      color: var(--color-text);
    }
    .text strong {
      color: var(--color-text-strong);
    }
  `,
})
export class SequenceBanner {
  readonly session = input.required<RepositorySession>();
  protected readonly actions = inject(RepositoryActions);
  private readonly operations = inject(OperationsStore);
  protected readonly flowPending = signal('');

  protected readonly sequence = computed(() => this.session().workingCopy().sequence);
  protected readonly conflicts = computed(
    () => (this.session().workingCopy().conflicts ?? []).length,
  );
  protected readonly ready = computed(() => this.conflicts() === 0);

  protected readonly title = computed(() => {
    const sequence = this.sequence();
    if (!sequence) return '';
    const what = TITLES[sequence.kind] ?? 'In progress';
    const source = sequence.source
      ? ` ${sequence.source}`
      : sequence.current
        ? ` ${shortHash(sequence.current)}`
        : '';
    const step = sequence.steps ? ` · commit ${sequence.step} of ${sequence.steps}` : '';
    return `${what}${source}${step}`;
  });

  protected readonly detail = computed(() => {
    const sequence = this.sequence();
    if (!sequence) return '';
    if (sequence.stopped === 'edit')
      return `Stopped at ${shortHash(sequence.current)} to edit. Change files, amend, then continue.`;
    if (this.conflicts() > 0)
      return `${this.conflicts()} ${this.conflicts() === 1 ? 'file has' : 'files have'} conflicts. Resolve them in File status.`;
    return 'Every conflict is resolved. Continue to go on.';
  });

  constructor() {
    effect(() => {
      this.session().workingCopy();
      void GitFlowService.Pending(this.session().repositoryId).then((title) =>
        this.flowPending.set(title ?? ''),
      );
    });
  }

  protected async resume(): Promise<void> {
    const id = this.session().repositoryId;
    await this.operations.runOutcome('Finish git flow', () => GitFlowService.Resume(id));
    const title = await GitFlowService.Pending(id);
    if (id === this.session().repositoryId) this.flowPending.set(title ?? '');
  }
}
