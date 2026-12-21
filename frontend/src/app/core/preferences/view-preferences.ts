import { Injectable, signal, type WritableSignal } from '@angular/core';

/** The toolbar items of section 7.4, by identifier. */
export const TOOLBAR_ITEMS = [
  'commit',
  'pull',
  'push',
  'fetch',
  'separator',
  'branch',
  'merge',
  'stash',
  'discard',
  'tag',
  'separator',
  'gitFlow',
  'space',
  'remote',
  'finder',
  'terminal',
  'actions',
] as const;

/** Every item that can be put on the toolbar. */
export const AVAILABLE_TOOLBAR_ITEMS = [
  'commit',
  'pull',
  'push',
  'fetch',
  'branch',
  'merge',
  'rebase',
  'stash',
  'discard',
  'tag',
  'gitFlow',
  'search',
  'remote',
  'finder',
  'terminal',
  'actions',
  'settings',
  'separator',
  'space',
];

export type ToolbarStyle = 'iconAndLabel' | 'iconOnly' | 'labelOnly' | 'hidden';
export type DiffMode = 'unified' | 'split';
export type HistoryLayout = 'below' | 'beside';
export type Density = 'compact' | 'regular' | 'roomy';

function stored<T>(key: string, fallback: T): WritableSignal<T> {
  let initial = fallback;
  try {
    const text = localStorage.getItem(key);
    if (text !== null) {
      initial = JSON.parse(text) as T;
    }
  } catch {
    // A bad value gives the default.
  }
  const value = signal<T>(initial);
  const set = value.set.bind(value);
  value.set = (next: T) => {
    set(next);
    try {
      localStorage.setItem(key, JSON.stringify(next));
    } catch {
      // The choice still applies to this session.
    }
  };
  value.update = (change: (current: T) => T) => value.set(change(value()));
  return value;
}

/**
 * View preferences, kept in localStorage under slophaus.* keys
 * (section 9.3 of the plan).
 */
@Injectable({ providedIn: 'root' })
export class ViewPreferences {
  readonly sidebarWidth = stored('slophaus.sidebar.width', 264);
  readonly sidebarVisible = stored('slophaus.sidebar.visible', true);
  readonly sidebarSections = stored<string[]>('slophaus.sidebar.sections', [
    'workspace',
    'branches',
    'tags',
    'remotes',
    'stashes',
    'worktrees',
  ]);
  readonly collapsedSections = stored<string[]>('slophaus.sidebar.collapsed', ['tags']);
  readonly toolbarStyle = stored<ToolbarStyle>('slophaus.toolbar.style', 'iconAndLabel');
  readonly toolbarItems = stored<string[]>('slophaus.toolbar.items', [...TOOLBAR_ITEMS]);
  readonly historyLayout = stored<HistoryLayout>('slophaus.history.layout', 'below');
  readonly historySplit = stored('slophaus.history.splits', 0.55);
  readonly detailsSplit = stored('slophaus.history.detailsSplit', 0.42);
  readonly statusSplit = stored('slophaus.status.splits', 0.4);
  readonly diffMode = stored<DiffMode>('slophaus.diff.mode', 'unified');
  readonly density = stored<Density>('slophaus.density', 'regular');
  readonly codeFontSize = stored('slophaus.font.codeSize', 12);
  readonly bottomPanelOpen = stored('slophaus.bottomPanel.open', false);
  readonly bottomPanelHeight = stored('slophaus.bottomPanel.height', 260);
  readonly statusListMode = stored<'list' | 'tree'>('slophaus.status.listMode', 'list');
  readonly historyColumns = stored<string[]>('slophaus.history.columns', [
    'graph',
    'description',
    'date',
    'author',
    'commit',
  ]);

  /** A dialog's remembered choices, per repository. */
  remembered<T>(dialog: string, repositoryId: string, fallback: T): T {
    try {
      const text = localStorage.getItem(`slophaus.dialogs.${dialog}.${repositoryId}`);
      return text === null ? fallback : { ...fallback, ...(JSON.parse(text) as T) };
    } catch {
      return fallback;
    }
  }

  remember<T>(dialog: string, repositoryId: string, value: T): void {
    try {
      localStorage.setItem(`slophaus.dialogs.${dialog}.${repositoryId}`, JSON.stringify(value));
    } catch {
      // Nothing to remember then.
    }
  }
}
