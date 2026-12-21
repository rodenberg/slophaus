import { Component, inject, output } from '@angular/core';
import { RepositoryActions } from '@core/commands/repository-actions';
import { OperationsStore } from '@core/operations/operations-store';
import { onMacOS } from '@core/runtime/desktop-host';
import { ThemeStore } from '@core/theme/theme-store';
import { NoticeList } from '@features/overlays/notice-list';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { signal } from '@angular/core';
import { ViewPreferences } from '@core/preferences/view-preferences';

/** Brand, the palette entry and four icon buttons (section 7.2). */
@Component({
  selector: 'app-title-bar',
  imports: [Icon, IconButton, NoticeList],
  template: `
    <div class="brand" [class.inset]="macOS">
      <app-icon name="branch" [size]="18" class="mark" />
      <span>slop<b>haus</b></span>
    </div>
    <button type="button" class="palette" (click)="openPalette.emit()">
      <span>Search commits, branches, files and commands</span>
      <kbd>{{ macOS ? '⌘' : 'Ctrl' }}</kbd><kbd>K</kbd>
    </button>
    <div class="buttons">
      <app-icon-button
        [icon]="theme.appearance() === 'dark' ? 'sun' : 'moon'"
        label="Switch light and dark"
        (pressed)="actions.toggleAppearance()"
      />
      <app-icon-button
        icon="sidebar"
        label="Show or hide the sidebar"
        (pressed)="toggleSidebar()"
      />
      <span class="bell">
        <app-icon-button icon="bell" label="Notifications" (pressed)="toggleNotices()" />
        @if (operations.unreadFailure()) {
          <span class="dot"></span>
        }
      </span>
      <app-icon-button icon="settings" label="Settings" (pressed)="openSettings.emit()" />
    </div>
    @if (noticesOpen()) {
      <app-notice-list (closed)="noticesOpen.set(false)" />
    }
  `,
  styles: `
    :host {
      position: relative;
      display: grid;
      grid-template-columns: 1fr minmax(320px, 560px) 1fr;
      align-items: center;
      flex: none;
      height: var(--title-bar-height);
      padding: 0 12px;
      --wails-draggable: drag;
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 8px;
      color: var(--color-text-strong);
      font-size: var(--text-lg);
      font-weight: 500;
    }
    .brand.inset {
      padding-left: 72px;
    }
    .brand b {
      color: var(--color-accent);
      font-weight: 600;
    }
    .mark {
      color: var(--color-accent);
    }
    .palette {
      display: flex;
      align-items: center;
      gap: 4px;
      height: 32px;
      padding: 0 8px 0 12px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
      color: var(--color-text-subtle);
      cursor: pointer;
      --wails-draggable: no-drag;
    }
    .palette span {
      flex: 1;
      text-align: left;
    }
    kbd {
      min-width: 18px;
      padding: 1px 4px;
      border: 1px solid var(--color-border);
      border-radius: 4px;
      font-family: var(--font-sans);
      font-size: var(--text-xs);
    }
    .buttons {
      display: flex;
      justify-content: flex-end;
      gap: 4px;
      --wails-draggable: no-drag;
    }
    .bell {
      position: relative;
    }
    .dot {
      position: absolute;
      top: 4px;
      right: 4px;
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--color-danger);
    }
  `,
})
export class TitleBar {
  readonly openPalette = output<void>();
  readonly openSettings = output<void>();
  protected readonly theme = inject(ThemeStore);
  protected readonly actions = inject(RepositoryActions);
  protected readonly operations = inject(OperationsStore);
  protected readonly noticesOpen = signal(false);
  private readonly preferences = inject(ViewPreferences);
  protected readonly macOS = onMacOS();

  protected toggleSidebar(): void {
    this.preferences.sidebarVisible.update((visible) => !visible);
  }

  protected toggleNotices(): void {
    this.noticesOpen.update((open) => !open);
    this.operations.unreadFailure.set(false);
  }
}
