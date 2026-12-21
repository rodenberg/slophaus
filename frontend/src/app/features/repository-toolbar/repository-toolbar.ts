import { Component, computed, inject, input } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { CustomAction } from '@backend/domain';
import { Service as CustomActionsService } from '@backend/features/customactions';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CustomActionRunner } from '@features/dialogs/custom-action-runner';
import { Icon, type IconName } from '@shared/icon';

interface ToolbarItem {
  id: string;
  label: string;
  icon: IconName;
  badge?: number;
  disabled?: boolean;
  spinning?: boolean;
  run: (event: MouseEvent) => void;
}

/**
 * The everyday actions of the repository in front (section 7.4). Items,
 * their order and the style come from the view preferences; Option-click
 * on Pull and Push skips the dialog.
 */
@Component({
  selector: 'app-repository-toolbar',
  imports: [Icon],
  template: `
    @for (id of preferences.toolbarItems(); track $index) {
      @if (id === 'separator') {
        <span class="separator"></span>
      } @else if (id === 'space') {
        <span class="space"></span>
      } @else if (items()[id]; as item) {
        <button
          type="button"
          class="item"
          [class.compact]="preferences.toolbarStyle() !== 'iconAndLabel'"
          [disabled]="item.disabled"
          [title]="item.label"
          (click)="item.run($event)"
          (contextmenu)="customize($event)"
        >
          @if (preferences.toolbarStyle() !== 'labelOnly') {
            <span class="icon-wrap">
              <app-icon [name]="item.icon" [size]="22" [class.spinning]="item.spinning" />
              @if (item.badge) {
                <span class="count">{{ item.badge }}</span>
              }
            </span>
          }
          @if (preferences.toolbarStyle() !== 'iconOnly') {
            <span class="label">{{ item.label }}</span>
          }
        </button>
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 2px;
      flex: none;
      margin: 6px 12px 8px;
      padding: 4px 8px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface);
    }
    .item {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 2px;
      min-width: 58px;
      padding: 4px 6px;
      border: none;
      border-radius: var(--radius-md);
      background: transparent;
      color: var(--color-text);
      cursor: pointer;
    }
    .item.compact {
      min-width: 36px;
      flex-direction: row;
    }
    .item:hover:not(:disabled) {
      background: var(--color-hover);
    }
    .item:disabled {
      opacity: 0.4;
      cursor: default;
    }
    .icon-wrap {
      position: relative;
      display: inline-flex;
      color: var(--color-accent);
    }
    .count {
      position: absolute;
      top: -6px;
      right: -10px;
      min-width: 16px;
      height: 16px;
      padding: 0 4px;
      border-radius: 8px;
      background: var(--color-accent);
      color: var(--color-on-accent);
      font-size: 10px;
      font-weight: 700;
      line-height: 16px;
      text-align: center;
    }
    .label {
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .separator {
      width: 1px;
      height: 32px;
      margin: 0 6px;
      background: var(--color-border);
    }
    .space {
      flex: 1;
    }
    .spinning {
      animation: spin 1s linear infinite;
    }
    @keyframes spin {
      to {
        transform: rotate(360deg);
      }
    }
  `,
})
export class RepositoryToolbar {
  readonly repositoryId = input.required<string>();
  protected readonly preferences = inject(ViewPreferences);
  private readonly sessions = inject(SessionsStore);
  private readonly actions = inject(RepositoryActions);
  private readonly operations = inject(OperationsStore);
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly runner = inject(CustomActionRunner);

  protected readonly items = computed<Record<string, ToolbarItem>>(() => {
    const session = this.sessions.session(this.repositoryId());
    const workingCopy = session.workingCopy();
    const sequence = !!workingCopy.sequence;
    const running = this.operations.forRepository(this.repositoryId());
    const flow = session.gitFlow();
    const items: ToolbarItem[] = [
      {
        id: 'commit',
        label: 'Commit',
        icon: 'check',
        badge: session.changeCount(),
        run: () => this.actions.commit(),
      },
      {
        id: 'pull',
        label: 'Pull',
        icon: 'pull',
        badge: workingCopy.behind,
        disabled: sequence,
        run: (event) => this.pull(event),
      },
      {
        id: 'push',
        label: 'Push',
        icon: 'push',
        badge: workingCopy.ahead,
        disabled: sequence,
        run: (event) => this.push(event),
      },
      {
        id: 'fetch',
        label: 'Fetch',
        icon: 'fetch',
        spinning: running?.title.startsWith('Fetch'),
        run: () => void this.actions.fetch(),
      },
      {
        id: 'branch',
        label: 'Branch',
        icon: 'branch',
        run: () => this.actions.showDialog('newBranch'),
      },
      {
        id: 'merge',
        label: 'Merge',
        icon: 'merge',
        disabled: sequence,
        run: () => this.actions.showDialog('merge'),
      },
      {
        id: 'rebase',
        label: 'Rebase',
        icon: 'fork',
        disabled: sequence,
        run: () => this.actions.showDialog('rebase'),
      },
      {
        id: 'stash',
        label: 'Stash',
        icon: 'stash',
        disabled: session.changeCount() === 0,
        run: () => this.actions.showDialog('stash'),
      },
      {
        id: 'discard',
        label: 'Discard',
        icon: 'discard',
        disabled: session.changeCount() === 0,
        run: () => this.actions.showDialog('discard'),
      },
      {
        id: 'tag',
        label: 'Tag',
        icon: 'tag',
        run: () => this.actions.showDialog('tag'),
      },
      {
        id: 'gitFlow',
        label: flow?.action === 'finish' ? 'Finish' : 'Git flow',
        icon: 'gitFlow',
        disabled: sequence,
        run: () => this.actions.gitFlow(),
      },
      {
        id: 'search',
        label: 'Search',
        icon: 'search',
        run: () => this.actions.showView('search'),
      },
      {
        id: 'remote',
        label: 'Remote',
        icon: 'globe',
        disabled: session.remotes().length === 0,
        run: () => void this.actions.openRemote(),
      },
      {
        id: 'finder',
        label: FILE_MANAGER,
        icon: 'finder',
        run: () => void this.actions.finder(),
      },
      {
        id: 'terminal',
        label: 'Terminal',
        icon: 'terminal',
        run: () => void this.actions.terminal(),
      },
      {
        id: 'actions',
        label: 'Actions',
        icon: 'toolbox',
        run: (event) => void this.actionsMenu(event),
      },
      {
        id: 'settings',
        label: 'Settings',
        icon: 'settings',
        run: () => this.actions.showDialog('repositorySettings'),
      },
    ];
    return Object.fromEntries(items.map((item) => [item.id, item]));
  });

  private pull(event: MouseEvent): void {
    if (event.altKey) {
      const id = this.repositoryId();
      void SynchronizationService.PullDefaults(id).then((options) =>
        this.operations.runOutcome('Pull', () => SynchronizationService.Pull(id, options, false)),
      );
      return;
    }
    this.actions.showDialog('pull');
  }

  private push(event: MouseEvent): void {
    if (event.altKey) {
      const id = this.repositoryId();
      void this.operations.runOutcome('Push', () => SynchronizationService.PushCurrent(id));
      return;
    }
    this.actions.showDialog('push');
  }

  private async actionsMenu(event: MouseEvent): Promise<void> {
    const actions = (await CustomActionsService.List(this.repositoryId())) ?? [];
    const items = actions
      .filter((action) => (action.targets ?? []).includes('repository'))
      .map((action) => ({
        title: action.name,
        disabled: !action.approved,
        run: () =>
          void this.runner.run(action as CustomAction & { questions: string[] | null }, {
            repositoryId: this.repositoryId(),
          }),
      }));
    this.contextMenu.open(
      event,
      items.length
        ? items
        : [
            {
              title: 'No custom actions yet. Add them in the settings.',
              disabled: true,
            },
          ],
    );
  }

  protected customize(event: MouseEvent): void {
    this.contextMenu.open(event, [
      {
        title: 'Icon and label',
        run: () => this.preferences.toolbarStyle.set('iconAndLabel'),
      },
      {
        title: 'Icon only',
        run: () => this.preferences.toolbarStyle.set('iconOnly'),
      },
      {
        title: 'Label only',
        run: () => this.preferences.toolbarStyle.set('labelOnly'),
      },
      {
        title: 'Customize…',
        icon: 'settings',
        run: () => this.actions.shell.openSettings(),
      },
    ]);
  }
}
