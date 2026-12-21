import { Component, computed, effect, inject, signal } from '@angular/core';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as OperationsService } from '@backend/features/operations';
import { Service as RepositoriesService } from '@backend/features/repositories';
import { RepositoryActions } from '@core/commands/repository-actions';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { ago } from '@shared/format';
import { Icon } from '@shared/icon';

/** Branch, ahead and behind, fetch state, the running operation, path,
 * signing and Git version (section 7.24). */
@Component({
  selector: 'app-status-bar',
  imports: [Icon],
  template: `
    @if (session(); as session) {
      @let workingCopy = session.workingCopy();
      @let references = session.references();
      <button type="button" class="item" (click)="actions.showView('history')">
        <app-icon name="branch" [size]="14" />
        {{ references.branch || (references.unborn ? 'No commits yet' : 'Detached HEAD') }}
      </button>
      @if (workingCopy.upstream) {
        <span class="item"
          >↑{{ workingCopy.ahead }} ↓{{ workingCopy.behind }} against
          {{ workingCopy.upstream }}</span
        >
      } @else if (references.branch) {
        <button type="button" class="item" (click)="actions.showDialog('push')">
          No upstream · Publish
        </button>
      }
      <span class="divider"></span>
      <button type="button" class="item" (click)="actions.fetch()">
        <app-icon name="fetch" [size]="14" />
        {{ session.lastFetch() ? 'Fetched ' + ago(session.lastFetch()) : 'Never fetched' }}
      </button>
    }
    @if (running(); as running) {
      <span class="item running">
        <app-icon name="spinner" [size]="14" class="spin" />
        {{ running.title
        }}{{ running.phase ? ' · ' + running.phase + ' ' + running.percent + '%' : '' }}
        <button type="button" class="cancel" (click)="cancel(running.id)">Cancel</button>
      </span>
    }
    <span class="space"></span>
    @if (workspace.active(); as repository) {
      <button type="button" class="item" (click)="reveal(repository.path)">
        {{ shortPath(repository.path) }}
      </button>
    }
    @if (signing()) {
      <span class="item"><app-icon name="key" [size]="14" />{{ signing() }}</span>
    }
    @if (settings.git(); as git) {
      <span class="item" [class.warning]="!git.supported"
        >git {{ git.version || 'not found' }}</span
      >
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 4px;
      flex: none;
      height: var(--status-bar-height);
      padding: 0 12px;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .item {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      height: 24px;
      padding: 0 6px;
      border: none;
      border-radius: var(--radius-sm);
      background: transparent;
      color: inherit;
      font-size: inherit;
      white-space: nowrap;
    }
    button.item {
      cursor: pointer;
    }
    button.item:hover {
      background: var(--color-hover);
      color: var(--color-text-strong);
    }
    .divider {
      width: 1px;
      height: 14px;
      background: var(--color-border);
    }
    .space {
      flex: 1;
    }
    .warning {
      color: var(--color-warning);
    }
    .running {
      color: var(--color-text-strong);
    }
    .cancel {
      border: none;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
    }
    .spin {
      animation: spin 1s linear infinite;
    }
    @keyframes spin {
      to {
        transform: rotate(360deg);
      }
    }
  `,
})
export class StatusBar {
  protected readonly workspace = inject(WorkspaceStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly actions = inject(RepositoryActions);
  protected readonly settings = inject(SettingsStore);
  private readonly operations = inject(OperationsStore);
  protected readonly ago = ago;

  protected readonly session = computed(() => {
    const id = this.workspace.activeId();
    return id ? this.sessions.session(id) : undefined;
  });

  protected readonly running = computed(() => {
    const id = this.workspace.activeId();
    return this.operations
      .running()
      .find((operation) => !id || operation.repositoryId === id || !operation.repositoryId);
  });

  /** Which key signs commits, read when the repository in front changes. */
  protected readonly signing = signal('');

  constructor() {
    effect(() => {
      const id = this.workspace.activeId();
      this.signing.set('');
      if (id) {
        void WorkingCopyService.Identity(id).then((identity) => {
          if (identity?.signs) {
            this.signing.set(
              identity.format === 'ssh' ? 'Signing with SSH key' : 'Signing with GPG key',
            );
          }
        });
      }
    });
  }

  protected shortPath(path: string): string {
    return path.replace(/^\/Users\/[^/]+/, '~');
  }

  protected reveal(path: string): void {
    void EditorsService.Reveal(path);
  }

  protected cancel(id: string): void {
    void OperationsService.Cancel(id);
    void RepositoriesService.CancelClone(id);
  }
}
