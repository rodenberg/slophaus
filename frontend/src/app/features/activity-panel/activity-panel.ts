import { Component, effect, inject, input, signal } from '@angular/core';
import type { Operation } from '@backend/domain';
import { Service as OperationsService } from '@backend/features/operations';
import { OperationsStore } from '@core/operations/operations-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import type { RepositorySession } from '@core/workspace/repository-session';
import { Icon } from '@shared/icon';

/**
 * The activity log (section 6.32): every operation with its commands,
 * arguments, duration, exit code and output. Failed ones can be retried.
 */
@Component({
  selector: 'app-activity-panel',
  imports: [Icon],
  template: `
    <div class="header">
      <span class="section-title">Activity</span>
      <span class="space"></span>
      <button type="button" class="button small" (click)="clear()">Clear</button>
    </div>
    <div class="rows">
      @for (operation of operations(); track operation.id) {
        <div class="operation" [class]="operation.result">
          <button type="button" class="summary" (click)="toggle(operation.id)">
            <app-icon
              [name]="open() === operation.id ? 'chevronDown' : 'chevronRight'"
              [size]="11"
            />
            <app-icon
              [name]="
                operation.result === 'succeeded'
                  ? 'passed'
                  : operation.result === 'running'
                    ? 'spinner'
                    : 'failed'
              "
              [size]="14"
              class="state"
            />
            <span class="time">{{ time(operation.startedAt) }}</span>
            <span class="title">{{ operation.title }}</span>
            <span class="message">{{ operation.message }}</span>
            <span class="duration">{{ duration(operation) }}</span>
          </button>
          @if (open() === operation.id) {
            @for (command of operation.commands; track $index) {
              <div class="command">
                <div class="command-line">
                  <code>git {{ command.arguments?.join(' ') }}</code>
                  <span class="muted"
                    >exit {{ command.exitCode }} · {{ command.milliseconds }} ms</span
                  >
                  <button
                    type="button"
                    class="button small"
                    (click)="copy(command.arguments ?? [])"
                  >
                    Copy
                  </button>
                </div>
                @if (command.output) {
                  <pre>{{ command.output }}</pre>
                }
              </div>
            }
            @if (operation.result === 'failed') {
              <button type="button" class="button small retry" (click)="retry(operation.id)">
                Retry
              </button>
            }
          }
        </div>
      } @empty {
        <div class="empty">
          No operations yet. Everything Slophaus runs in this repository shows here.
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex: none;
      flex-direction: column;
      min-height: 120px;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-background);
    }
    .header {
      display: flex;
      align-items: center;
      padding: 6px 12px;
      border-bottom: 1px solid var(--color-border);
    }
    .space {
      flex: 1;
    }
    .rows {
      flex: 1;
      overflow-y: auto;
    }
    .summary {
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      height: 28px;
      padding: 0 12px;
      border: none;
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .summary:hover {
      background: var(--color-hover);
    }
    .succeeded .state {
      color: var(--color-success);
    }
    .failed .state {
      color: var(--color-danger);
    }
    .time {
      color: var(--color-text-subtle);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
    }
    .title {
      color: var(--color-text-strong);
    }
    .message {
      flex: 1;
      overflow: hidden;
      color: var(--color-danger);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .duration {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .command {
      margin: 0 12px 6px 40px;
    }
    .command-line {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    code,
    pre {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      user-select: text;
    }
    code {
      flex: 1;
      color: var(--color-text-strong);
    }
    pre {
      max-height: 200px;
      margin: 4px 0 0;
      padding: 8px;
      overflow: auto;
      border-radius: var(--radius-sm);
      background: var(--color-field);
      color: var(--color-text-muted);
      white-space: pre-wrap;
    }
    .retry {
      margin: 0 0 8px 40px;
    }
    .empty {
      padding: 16px;
      color: var(--color-text-subtle);
    }
  `,
})
export class ActivityPanel {
  readonly session = input.required<RepositorySession>();
  private readonly store = inject(OperationsStore);
  protected readonly operations = signal<Operation[]>([]);
  protected readonly open = signal('');

  constructor() {
    effect(() => {
      void this.refresh(this.session().repositoryId);
    });
    onRuntimeEvent('operation:finished', () => void this.refresh(this.session().repositoryId));
    onRuntimeEvent('operation:started', () => void this.refresh(this.session().repositoryId));
  }

  private async refresh(id: string): Promise<void> {
    this.operations.set((await OperationsService.Log(id, 200).catch(() => [])) ?? []);
  }

  protected toggle(id: string): void {
    this.open.set(this.open() === id ? '' : id);
  }

  protected time(value: unknown): string {
    return new Date(String(value)).toLocaleTimeString(undefined, {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  }

  protected duration(operation: Operation): string {
    if (operation.result === 'running') return '';
    const milliseconds =
      new Date(String(operation.finishedAt)).getTime() -
      new Date(String(operation.startedAt)).getTime();
    return milliseconds < 1000 ? `${milliseconds} ms` : `${(milliseconds / 1000).toFixed(1)} s`;
  }

  protected copy(arguments_: string[]): void {
    void navigator.clipboard.writeText('git ' + arguments_.join(' '));
  }

  protected async retry(id: string): Promise<void> {
    await this.store.run('Retry', () => OperationsService.Retry(id));
  }

  protected async clear(): Promise<void> {
    await OperationsService.ClearLog(this.session().repositoryId);
    await this.refresh(this.session().repositoryId);
  }
}
