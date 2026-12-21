import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Service as HistoryService } from '@backend/features/history';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { WORKING_COPY, type RepositorySession } from '@core/workspace/repository-session';
import { StatusView } from '@features/status-view/status-view';
import { Icon } from '@shared/icon';
import { ResizeHandle } from '@shared/resize-handle';
import { CommitDetailsView } from './commit-details';
import { CommitList } from './commit-list';

const MINIMUM_SPLIT = 0.2;
const MAXIMUM_SPLIT = 0.85;

/** History: options, the commit list with the graph, and the details of the
 * selection below or beside it (mockup 01). */
@Component({
  selector: 'app-history-view',
  imports: [CommitList, CommitDetailsView, StatusView, Icon, FormsModule, ResizeHandle],
  template: `
    <div class="panel list-panel" [style.flex-basis.%]="preferences.historySplit() * 100">
      <div class="options">
        <select
          class="select"
          [ngModel]="session().historyOptions().scope"
          (ngModelChange)="session().setHistoryOptions({ scope: $event })"
        >
          <option value="all">All branches</option>
          <option value="current">Current branch</option>
        </select>
        <label class="check"
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="session().historyOptions().remotes"
            (ngModelChange)="session().setHistoryOptions({ remotes: $event })"
          />
          Remote branches</label
        >
        <label class="check"
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="session().historyOptions().firstParent"
            (ngModelChange)="session().setHistoryOptions({ firstParent: $event })"
          />
          First parent</label
        >
        <select
          class="select"
          [ngModel]="session().historyOptions().order"
          (ngModelChange)="session().setHistoryOptions({ order: $event })"
        >
          <option value="date">Date order</option>
          <option value="topological">Ancestor order</option>
        </select>
        <span class="space"></span>
        <label class="jump">
          <span class="muted">Jump to:</span>
          <app-icon name="search" [size]="14" />
          <input
            class="text-input"
            placeholder="Hash, branch or tag"
            [(ngModel)]="jump"
            (keydown.enter)="jumpTo()"
          />
        </label>
        <select
          class="select"
          [ngModel]="preferences.historyLayout()"
          (ngModelChange)="preferences.historyLayout.set($event)"
          title="Where the details go"
        >
          <option value="below">Details below</option>
          <option value="beside">Details beside</option>
        </select>
      </div>
      <app-commit-list [session]="session()" />
    </div>
    <app-resize-handle
      [axis]="preferences.historyLayout() === 'below' ? 'vertical' : 'horizontal'"
      class="split"
      [style]="handleStyle()"
      (moved)="resize($event)"
      (reset)="preferences.historySplit.set(0.55)"
    />
    <div class="panel details-panel">
      @if (selected().length === 0) {
        <div class="empty">Select a commit to see its changes.</div>
      } @else if (selected()[0] === workingCopy) {
        <app-status-view [session]="session()" [embedded]="true" />
      } @else {
        <app-commit-details [session]="session()" [hashes]="selected()" />
      }
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      flex-direction: column;
      gap: 8px;
      min-height: 0;
    }
    :host(.beside) {
      flex-direction: row;
    }
    .panel {
      display: flex;
      flex-direction: column;
      min-width: 0;
      min-height: 0;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-background);
    }
    .list-panel {
      flex: 0 0 auto;
    }
    .details-panel {
      flex: 1;
    }
    .details-panel > * {
      flex: 1;
      min-height: 0;
    }
    .options {
      display: flex;
      flex: none;
      align-items: center;
      gap: 8px;
      padding: 8px 10px;
      border-bottom: 1px solid var(--color-border);
    }
    .check {
      display: flex;
      align-items: center;
      gap: 6px;
      height: 28px;
      padding: 0 10px;
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
    }
    .space {
      flex: 1;
    }
    .jump {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .jump input {
      width: 200px;
      height: 28px;
    }
    app-commit-list {
      flex: 1;
    }
    .empty {
      padding: 24px;
      color: var(--color-text-subtle);
    }
  `,
  host: { '[class.beside]': "preferences.historyLayout() === 'beside'" },
})
export class HistoryView {
  readonly session = input.required<RepositorySession>();
  protected readonly preferences = inject(ViewPreferences);
  private readonly operations = inject(OperationsStore);
  protected readonly workingCopy = WORKING_COPY;
  protected jump = '';
  private readonly host = signal(0);

  protected readonly selected = computed(() => this.session().selectedCommits());

  protected readonly handleStyle = computed(() =>
    this.preferences.historyLayout() === 'below'
      ? `top: calc(${this.preferences.historySplit() * 100}% + 0px)`
      : `left: calc(${this.preferences.historySplit() * 100}% + 0px)`,
  );

  protected resize(delta: number): void {
    const element = document.querySelector('app-history-view') as HTMLElement | null;
    const size =
      this.preferences.historyLayout() === 'below'
        ? (element?.clientHeight ?? 800)
        : (element?.clientWidth ?? 1200);
    this.preferences.historySplit.update((split) =>
      Math.min(MAXIMUM_SPLIT, Math.max(MINIMUM_SPLIT, split + delta / size)),
    );
    this.host.update((value) => value + 1);
  }

  protected async jumpTo(): Promise<void> {
    const name = this.jump.trim();
    if (!name) return;
    const hash = await this.operations.run('Jump', () =>
      HistoryService.Resolve(this.session().repositoryId, name),
    );
    if (hash) {
      if (
        !this.session()
          .graphNodes()
          .some((node) => node.hash === hash)
      ) {
        this.operations.notify(
          'info',
          'Not in the graph',
          `${name} is not in the branches shown. Choose "All branches".`,
        );
        return;
      }
      this.session().selectedCommits.set([hash]);
      this.jump = '';
    }
  }
}
