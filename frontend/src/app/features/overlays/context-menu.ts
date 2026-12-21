import { Component, computed, inject, signal } from '@angular/core';
import { ContextMenuStore, type MenuItem } from '@core/dialogs/context-menu-store';
import { formatShortcut } from '@core/shortcuts/shortcut-format';
import { Icon } from '@shared/icon';

const MENU_WIDTH = 280;
const ITEM_HEIGHT = 28;

/** The context menu of rows, labels and buttons, with one level of submenu. */
@Component({
  selector: 'app-context-menu',
  imports: [Icon],
  host: { '(document:keydown.escape)': 'store.close()' },
  template: `
    @if (store.menu(); as menu) {
      <div
        class="catcher"
        (click)="store.close()"
        (contextmenu)="$event.preventDefault(); store.close()"
      ></div>
      <div class="menu" [style.left.px]="position().x" [style.top.px]="position().y" role="menu">
        @for (item of menu.items; track $index) {
          @if (!item.title) {
            <div class="separator"></div>
          } @else {
            <button
              type="button"
              class="entry"
              role="menuitem"
              [class.danger]="item.danger"
              [disabled]="item.disabled"
              (mouseenter)="open.set(item.children ? $index : -1)"
              (click)="choose(item)"
            >
              <span class="icon">
                @if (item.icon) {
                  <app-icon [name]="item.icon" [size]="14" />
                }
              </span>
              <span class="title">{{ item.title }}</span>
              @if (item.shortcut) {
                <span class="shortcut">{{ format(item.shortcut) }}</span>
              }
              @if (item.children) {
                <app-icon name="chevronRight" [size]="12" />
              }
              @if (item.children && open() === $index) {
                <div class="menu submenu" [style.top.px]="0">
                  @for (child of item.children; track $index) {
                    @if (!child.title) {
                      <div class="separator"></div>
                    } @else {
                      <button
                        type="button"
                        class="entry"
                        [class.danger]="child.danger"
                        [disabled]="child.disabled"
                        (click)="$event.stopPropagation(); choose(child)"
                      >
                        <span class="icon"></span>
                        <span class="title">{{ child.title }}</span>
                      </button>
                    }
                  }
                </div>
              }
            </button>
          }
        }
      </div>
    }
  `,
  styles: `
    .catcher {
      position: fixed;
      inset: 0;
      z-index: 400;
    }
    .menu {
      position: fixed;
      z-index: 401;
      width: 280px;
      padding: 4px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
    }
    .submenu {
      position: absolute;
      left: calc(100% - 4px);
    }
    .entry {
      position: relative;
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      height: 28px;
      padding: 0 8px;
      border: none;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .entry:hover:not(:disabled) {
      background: var(--color-accent-soft);
      color: var(--color-text-strong);
    }
    .entry:disabled {
      opacity: 0.45;
      cursor: default;
    }
    .entry.danger {
      color: var(--color-danger);
    }
    .icon {
      display: inline-flex;
      width: 16px;
      color: var(--color-text-muted);
    }
    .title {
      flex: 1;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .shortcut {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .separator {
      height: 1px;
      margin: 4px 6px;
      background: var(--color-border);
    }
  `,
})
export class ContextMenu {
  protected readonly store = inject(ContextMenuStore);
  protected readonly open = signal(-1);

  /** Keeps the menu inside the window. */
  protected readonly position = computed(() => {
    const menu = this.store.menu();
    if (!menu) {
      return { x: 0, y: 0 };
    }
    const height = menu.items.length * ITEM_HEIGHT + 8;
    return {
      x: Math.min(menu.x, window.innerWidth - MENU_WIDTH - 8),
      y: Math.max(8, Math.min(menu.y, window.innerHeight - height - 8)),
    };
  });

  protected format(shortcut: string): string {
    return formatShortcut(shortcut).join('');
  }

  protected choose(item: MenuItem): void {
    if (item.disabled || item.children) {
      return;
    }
    this.store.close();
    this.open.set(-1);
    item.run?.();
  }
}
