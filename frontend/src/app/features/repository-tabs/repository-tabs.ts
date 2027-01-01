import { Component, inject, signal } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { Repository } from '@backend/domain';
import { Service as EditorsService } from '@backend/features/editors';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ContextMenuStore, SEPARATOR } from '@core/dialogs/context-menu-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { Icon } from '@shared/icon';

/**
 * The Repositories tab, one tab per open repository with its avatar, name,
 * branch and a badge, and a + menu (section 7.3). Tabs reorder by dragging.
 */
@Component({
  selector: 'app-repository-tabs',
  imports: [Icon],
  template: `
    <button
      type="button"
      class="tab home"
      [class.active]="!workspace.activeId()"
      title="Repositories"
      (click)="workspace.activate('')"
    >
      <app-icon name="grid" />
      @if (!workspace.activeId()) {
        <span>Repositories</span>
      }
    </button>
    @for (repository of workspace.openRepositories(); track repository.id) {
      <div
        class="tab"
        role="tab"
        draggable="true"
        [class.active]="workspace.activeId() === repository.id"
        [class.dragging]="dragging() === repository.id"
        (click)="workspace.activate(repository.id)"
        (auxclick)="$event.button === 1 && workspace.close(repository.id)"
        (contextmenu)="menu($event, repository)"
        (dragstart)="dragging.set(repository.id)"
        (dragover)="$event.preventDefault(); dragOver(repository.id)"
        (dragend)="dragEnd()"
      >
        <span class="avatar" [style.background]="repository.avatarColor">{{
          repository.avatarLetter
        }}</span>
        <span class="name">{{ repository.name }}</span>
        <span class="branch">{{ branchOf(repository.id) }}</span>
        @if (badge(repository.id); as badge) {
          <span class="badge" [class.warning]="badge === '!'">{{ badge }}</span>
        }
        <button
          type="button"
          class="close"
          title="Close"
          (click)="$event.stopPropagation(); workspace.close(repository.id)"
        >
          <app-icon name="close" [size]="12" />
        </button>
      </div>
    }
    <button type="button" class="add" title="Open, clone or create" (click)="addMenu($event)">
      <app-icon name="plus" />
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 4px;
      flex: none;
      height: var(--tabs-height);
      padding: 0 12px;
      overflow-x: auto;
      /* The room beside the tabs moves the window; the tabs reorder. */
      --wails-draggable: drag;
    }
    .tab,
    .add {
      --wails-draggable: no-drag;
    }
    .tab {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 30px;
      padding: 0 8px 0 10px;
      border: 1px solid transparent;
      border-radius: var(--radius-md);
      background: transparent;
      color: var(--color-text-muted);
      cursor: pointer;
      white-space: nowrap;
    }
    .tab:hover {
      background: var(--color-hover);
    }
    .tab.active {
      border-color: var(--color-border);
      background: var(--color-surface);
      color: var(--color-text-strong);
    }
    .tab.dragging {
      opacity: 0.5;
    }
    .home {
      padding: 0 10px;
    }
    .avatar {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 18px;
      height: 18px;
      border-radius: 4px;
      color: #fff;
      font-size: 11px;
      font-weight: 700;
    }
    .name {
      font-weight: 500;
    }
    .branch {
      max-width: 180px;
      overflow: hidden;
      color: var(--color-text-subtle);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      text-overflow: ellipsis;
    }
    .badge {
      background: var(--color-accent-soft);
      color: var(--color-accent);
    }
    .badge.warning {
      background: color-mix(in srgb, var(--color-warning) 20%, transparent);
      color: var(--color-warning);
    }
    .close {
      display: inline-flex;
      padding: 2px;
      border: none;
      border-radius: 4px;
      background: transparent;
      color: var(--color-text-subtle);
      cursor: pointer;
      visibility: hidden;
    }
    .tab:hover .close,
    .tab.active .close {
      visibility: visible;
    }
    .close:hover {
      background: var(--color-hover);
      color: var(--color-text-strong);
    }
    .add {
      display: inline-flex;
      padding: 6px;
      border: none;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text-muted);
      cursor: pointer;
    }
    .add:hover {
      background: var(--color-hover);
    }
  `,
})
export class RepositoryTabs {
  protected readonly workspace = inject(WorkspaceStore);
  private readonly sessions = inject(SessionsStore);
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly dragging = signal('');

  protected branchOf(id: string): string {
    const session = this.sessions.peek(id);
    const branch = session?.references().branch;
    if (branch) {
      return branch;
    }
    return this.workspace.summaries()[id]?.branch ?? '';
  }

  /** The number of changes, the commits behind, or ! during a sequence. */
  protected badge(id: string): string {
    const session = this.sessions.peek(id);
    const summary = this.workspace.summaries()[id];
    if (session?.workingCopy().sequence || summary?.sequence) {
      return '!';
    }
    const changes = session ? session.changeCount() : (summary?.changes ?? 0);
    if (changes > 0) {
      return String(changes);
    }
    const behind = session ? session.workingCopy().behind : (summary?.behind ?? 0);
    return behind > 0 ? '↓' + behind : '';
  }

  protected dragOver(targetId: string): void {
    const moving = this.dragging();
    if (!moving || moving === targetId) {
      return;
    }
    const ids = this.workspace.openIds().filter((id) => id !== moving);
    ids.splice(
      ids.indexOf(targetId) +
        (this.workspace.openIds().indexOf(moving) < this.workspace.openIds().indexOf(targetId)
          ? 1
          : 0),
      0,
      moving,
    );
    this.workspace.openIds.set(ids);
  }

  protected dragEnd(): void {
    this.dragging.set('');
    void this.workspace.reorderTabs(this.workspace.openIds());
  }

  protected menu(event: MouseEvent, repository: Repository): void {
    this.contextMenu.open(event, [
      {
        title: 'Close',
        icon: 'close',
        run: () => void this.workspace.close(repository.id),
      },
      {
        title: 'Close others',
        run: () => {
          for (const id of this.workspace.openIds()) {
            if (id !== repository.id) void this.workspace.close(id);
          }
        },
      },
      SEPARATOR,
      {
        title: 'Show in ' + FILE_MANAGER,
        icon: 'finder',
        run: () => void EditorsService.Reveal(repository.path),
      },
      {
        title: 'Copy path',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(repository.path),
      },
    ]);
  }

  protected addMenu(event: MouseEvent): void {
    const recent = [...this.workspace.repositories()]
      .filter((repository) => !this.workspace.openIds().includes(repository.id))
      .sort((first, second) =>
        String(second.lastOpenedAt ?? '').localeCompare(String(first.lastOpenedAt ?? '')),
      )
      .slice(0, 10);
    this.contextMenu.open(event, [
      {
        title: 'Open a repository…',
        icon: 'folderOpen',
        run: () => void this.actions.openRepository(),
      },
      {
        title: 'Clone…',
        icon: 'download',
        run: () => this.actions.showDialogGlobal('clone'),
      },
      {
        title: 'Create…',
        icon: 'folderPlus',
        run: () => this.actions.showDialogGlobal('createRepository'),
      },
      ...(recent.length ? [SEPARATOR] : []),
      ...recent.map((repository) => ({
        title: repository.name,
        run: () => void this.workspace.open(repository.id),
      })),
    ]);
  }
}
