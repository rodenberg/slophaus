import { Component, input } from '@angular/core';
import { inject } from '@angular/core';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession } from '@core/workspace/repository-session';
import { ActivityPanel } from '@features/activity-panel/activity-panel';
import { BlameView } from '@features/blame-view/blame-view';
import { HistoryView } from '@features/history-view/history-view';
import { RepositorySidebar } from '@features/repository-sidebar/repository-sidebar';
import { SearchView } from '@features/search-view/search-view';
import { SequenceBanner } from '@features/sequence-banner/sequence-banner';
import { StashView } from '@features/stash-view/stash-view';
import { StatusView } from '@features/status-view/status-view';
import { ResizeHandle } from '@shared/resize-handle';

const MINIMUM_SIDEBAR = 200;
const MAXIMUM_SIDEBAR = 480;

/** One repository tab: sidebar, the view, the banner and the bottom panel. */
@Component({
  selector: 'app-repository-workspace',
  imports: [
    RepositorySidebar,
    HistoryView,
    StatusView,
    SearchView,
    StashView,
    BlameView,
    SequenceBanner,
    ActivityPanel,
    ResizeHandle,
  ],
  template: `
    @if (preferences.sidebarVisible()) {
      <app-repository-sidebar [session]="session()" [style.width.px]="preferences.sidebarWidth()" />
      <app-resize-handle
        class="sidebar-handle"
        [style.left.px]="preferences.sidebarWidth() - 4"
        (moved)="resizeSidebar($event)"
        (reset)="preferences.sidebarWidth.set(264)"
      />
    }
    <div class="column">
      <app-sequence-banner [session]="session()" />
      <div class="view">
        @switch (session().view()) {
          @case ('status') {
            <app-status-view [session]="session()" />
          }
          @case ('history') {
            <app-history-view [session]="session()" />
          }
          @case ('search') {
            <app-search-view [session]="session()" />
          }
          @case ('stash') {
            <app-stash-view [session]="session()" />
          }
          @case ('blame') {
            <app-blame-view [session]="session()" />
          }
        }
      </div>
      @if (bottomPanelOpen()) {
        <app-activity-panel
          [session]="session()"
          [style.height.px]="preferences.bottomPanelHeight()"
        />
      }
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      min-height: 0;
      padding: 0 8px 0 0;
    }
    app-repository-sidebar {
      flex: none;
    }
    .sidebar-handle {
      position: absolute;
    }
    .column {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: 8px;
      min-width: 0;
      padding-bottom: 8px;
    }
    .view {
      display: flex;
      flex: 1;
      min-height: 0;
    }
    .view > * {
      flex: 1;
      min-width: 0;
    }
  `,
})
export class RepositoryWorkspace {
  readonly session = input.required<RepositorySession>();
  readonly bottomPanelOpen = input(false);
  protected readonly preferences = inject(ViewPreferences);

  protected resizeSidebar(delta: number): void {
    this.preferences.sidebarWidth.update((width) =>
      Math.min(MAXIMUM_SIDEBAR, Math.max(MINIMUM_SIDEBAR, width + delta)),
    );
  }
}
