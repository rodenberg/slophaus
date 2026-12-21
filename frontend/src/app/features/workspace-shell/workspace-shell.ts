import { Component, computed, inject, signal } from '@angular/core';
import { RepositoryActions } from '@core/commands/repository-actions';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { ThemeLoader } from '@core/theme/theme-loader';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { CommandPalette } from '@features/command-palette/command-palette';
import { DialogHost } from '@features/dialogs/dialog-host';
import { Overlays } from '@features/overlays/overlays';
import { RepositoryBrowser } from '@features/repository-browser/repository-browser';
import { RepositoryTabs } from '@features/repository-tabs/repository-tabs';
import { RepositoryToolbar } from '@features/repository-toolbar/repository-toolbar';
import { RepositoryWorkspace } from '@features/workspace-shell/repository-workspace';
import { SettingsPage } from '@features/settings/settings-page';
import { StatusBar } from '@features/status-bar/status-bar';
import { TitleBar } from '@features/title-bar/title-bar';

/**
 * Overdrive's grid with two rows added: title bar, repository tabs, toolbar,
 * then the sidebar and main area, and the status bar (section 7.1).
 */
@Component({
  selector: 'app-workspace-shell',
  imports: [
    TitleBar,
    RepositoryTabs,
    RepositoryToolbar,
    RepositoryWorkspace,
    RepositoryBrowser,
    StatusBar,
    CommandPalette,
    DialogHost,
    Overlays,
    SettingsPage,
  ],
  template: `
    <app-title-bar (openPalette)="paletteOpen.set(true)" (openSettings)="settingsOpen.set(true)" />
    <app-repository-tabs />
    @if (active(); as repository) {
      @if (preferences.toolbarStyle() !== 'hidden') {
        <app-repository-toolbar [repositoryId]="repository.id" />
      }
      @if (sessions.session(repository.id); as session) {
        <app-repository-workspace
          [session]="session"
          [bottomPanelOpen]="bottomPanelOpen()"
          class="main"
        />
      }
    } @else {
      <app-repository-browser class="main" />
    }
    <app-status-bar />
    @if (paletteOpen()) {
      <app-command-palette (closed)="paletteOpen.set(false)" />
    }
    @if (settingsOpen()) {
      <app-settings-page (closed)="settingsOpen.set(false)" />
    }
    <app-dialog-host />
    <app-overlays />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      height: 100vh;
      background: var(--color-window);
    }
    .main {
      flex: 1;
      min-height: 0;
    }
  `,
})
export class WorkspaceShell {
  protected readonly workspace = inject(WorkspaceStore);
  protected readonly sessions = inject(SessionsStore);
  protected readonly preferences = inject(ViewPreferences);
  private readonly actions = inject(RepositoryActions);
  protected readonly paletteOpen = signal(false);
  protected readonly settingsOpen = signal(false);
  protected readonly bottomPanelOpen = this.preferences.bottomPanelOpen;
  protected readonly active = computed(() => this.workspace.active());

  constructor() {
    inject(ThemeLoader);
    this.actions.shell = {
      openPalette: () => this.paletteOpen.set(true),
      openSettings: () => this.settingsOpen.set(true),
      toggleBottomPanel: () => this.bottomPanelOpen.update((open) => !open),
    };
  }
}
