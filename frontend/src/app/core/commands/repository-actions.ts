import { inject, Injectable } from '@angular/core';
import { FILE_MANAGER } from '@core/runtime/desktop-host';
import type { Outcome } from '@backend/domain';
import { ApplicationService } from '@backend/app';
import { Service as EditorsService } from '@backend/features/editors';
import { Service as IntegrationService } from '@backend/features/integration';
import { Service as ReferencesService } from '@backend/features/references';
import { Service as SafetyService } from '@backend/features/safety';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { Dialogs } from '@backend/features/windowing';
import { DialogStore, type DialogKind } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import { CommandRegistry, type Command } from '@core/shortcuts/command-registry';
import { ThemeStore } from '@core/theme/theme-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import type { RepositorySession, RepositoryView } from '@core/workspace/repository-session';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { shortHash } from '@shared/format';

/** The window-level state the actions toggle. */
export interface ShellState {
  paletteOpen: boolean;
  settingsOpen: boolean;
}

/**
 * Every action of the interface, for the repository in front. The toolbar,
 * menus, palette and shortcuts all call these, so they cannot disagree
 * (section 11, Commands).
 */
@Injectable({ providedIn: 'root' })
export class RepositoryActions {
  private readonly workspace = inject(WorkspaceStore);
  private readonly sessions = inject(SessionsStore);
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  private readonly settings = inject(SettingsStore);
  private readonly registry = inject(CommandRegistry);
  private readonly theme = inject(ThemeStore);
  private readonly preferences = inject(ViewPreferences);

  /** Set by the shell: opens the palette and the settings page. */
  shell = {
    openPalette: () => {},
    openSettings: () => {},
    toggleBottomPanel: () => {},
  };

  constructor() {
    this.registry.register(...this.commands());
  }

  get id(): string {
    return this.workspace.activeId();
  }

  get session(): RepositorySession | undefined {
    const id = this.id;
    return id ? this.sessions.session(id) : undefined;
  }

  private hasRepository = () => !!this.workspace.activeId();
  private noSequence = () => this.hasRepository() && !this.session?.workingCopy().sequence;

  private commands(): Command[] {
    const repository = this.hasRepository;
    return [
      {
        identifier: 'palette.open',
        title: 'Command palette',
        group: 'General',
        icon: 'command',
        shortcut: 'Mod+K',
        run: () => this.shell.openPalette(),
      },
      {
        identifier: 'settings.open',
        title: 'Settings',
        group: 'General',
        icon: 'settings',
        shortcut: 'Mod+,',
        run: () => this.shell.openSettings(),
      },
      {
        identifier: 'appearance.toggle',
        title: 'Switch light and dark',
        group: 'General',
        icon: 'moon',
        run: () => this.toggleAppearance(),
      },
      {
        identifier: 'sidebar.toggle',
        title: 'Show or hide the sidebar',
        group: 'General',
        icon: 'sidebar',
        shortcut: 'Mod+\\',
        run: () => this.preferences.sidebarVisible.update((visible) => !visible),
      },
      {
        identifier: 'panel.toggle',
        title: 'Show or hide the activity panel',
        group: 'General',
        icon: 'list',
        shortcut: 'Mod+J',
        available: repository,
        run: () => this.shell.toggleBottomPanel(),
      },
      {
        identifier: 'repositories.show',
        title: 'Repositories',
        group: 'General',
        icon: 'grid',
        shortcut: 'Mod+0',
        run: () => void this.workspace.activate(''),
      },
      {
        identifier: 'repository.open',
        title: 'Open a repository…',
        group: 'Repository',
        icon: 'folderOpen',
        shortcut: 'Mod+O',
        run: () => void this.openRepository(),
      },
      {
        identifier: 'repository.clone',
        title: 'Clone…',
        group: 'Repository',
        icon: 'download',
        shortcut: 'Mod+Shift+O',
        run: () => this.dialogs.show('clone'),
      },
      {
        identifier: 'repository.create',
        title: 'Create a repository…',
        group: 'Repository',
        icon: 'folderPlus',
        run: () => this.dialogs.show('createRepository'),
      },
      {
        identifier: 'repository.scan',
        title: 'Scan a folder for repositories…',
        group: 'Repository',
        icon: 'search',
        run: () => this.dialogs.show('scanFolder'),
      },
      {
        identifier: 'tab.close',
        title: 'Close tab',
        group: 'Repository',
        icon: 'close',
        shortcut: 'Mod+W',
        available: repository,
        run: () => void this.workspace.close(this.id),
      },
      {
        identifier: 'tab.next',
        title: 'Next tab',
        group: 'Repository',
        shortcut: 'Control+Tab',
        run: () => this.workspace.cycle(1),
      },
      {
        identifier: 'tab.previous',
        title: 'Previous tab',
        group: 'Repository',
        shortcut: 'Control+Shift+Tab',
        run: () => this.workspace.cycle(-1),
      },
      {
        identifier: 'repository.refresh',
        title: 'Refresh',
        group: 'Repository',
        icon: 'refresh',
        shortcut: 'Mod+R',
        available: repository,
        run: () => this.refresh(),
      },
      {
        identifier: 'repository.settings',
        title: 'Repository settings…',
        group: 'Repository',
        icon: 'settings',
        available: repository,
        run: () => this.show('repositorySettings'),
      },
      {
        identifier: 'view.status',
        title: 'File status',
        group: 'View',
        icon: 'list',
        shortcut: 'Mod+1',
        available: repository,
        run: () => this.showView('status'),
      },
      {
        identifier: 'view.history',
        title: 'History',
        group: 'View',
        icon: 'history',
        shortcut: 'Mod+2',
        available: repository,
        run: () => this.showView('history'),
      },
      {
        identifier: 'view.search',
        title: 'Search',
        group: 'View',
        icon: 'search',
        shortcut: 'Mod+3',
        available: repository,
        run: () => this.showView('search'),
      },
      {
        identifier: 'commit.focus',
        title: 'Commit…',
        group: 'Changes',
        icon: 'check',
        shortcut: 'Mod+Shift+C',
        available: repository,
        run: () => this.commit(),
      },
      {
        identifier: 'stage.all',
        title: 'Stage all',
        group: 'Changes',
        icon: 'plus',
        shortcut: 'Mod+Shift+Enter',
        available: repository,
        run: () => void this.stageAll(),
      },
      {
        identifier: 'changes.discard',
        title: 'Discard changes…',
        group: 'Changes',
        icon: 'discard',
        shortcut: 'Mod+Shift+R',
        available: repository,
        run: () => this.show('discard'),
      },
      {
        identifier: 'sync.fetch',
        title: 'Fetch all remotes',
        group: 'Remote',
        icon: 'fetch',
        shortcut: 'Mod+Shift+F',
        available: repository,
        run: () => void this.fetch(),
      },
      {
        identifier: 'sync.pull',
        title: 'Pull…',
        group: 'Remote',
        icon: 'pull',
        shortcut: 'Mod+Shift+L',
        available: this.noSequence,
        run: () => this.show('pull'),
      },
      {
        identifier: 'sync.push',
        title: 'Push…',
        group: 'Remote',
        icon: 'push',
        shortcut: 'Mod+Shift+P',
        available: this.noSequence,
        run: () => this.show('push'),
      },
      {
        identifier: 'branch.create',
        title: 'New branch…',
        group: 'Branches',
        icon: 'branch',
        shortcut: 'Mod+Shift+B',
        available: repository,
        run: () => this.show('newBranch'),
      },
      {
        identifier: 'merge.open',
        title: 'Merge…',
        group: 'Branches',
        icon: 'merge',
        shortcut: 'Mod+Shift+M',
        available: this.noSequence,
        run: () => this.show('merge'),
      },
      {
        identifier: 'rebase.open',
        title: 'Rebase…',
        group: 'Branches',
        icon: 'fork',
        shortcut: 'Mod+Alt+R',
        available: this.noSequence,
        run: () => this.show('rebase'),
      },
      {
        identifier: 'tag.create',
        title: 'New tag…',
        group: 'Branches',
        icon: 'tag',
        shortcut: 'Mod+Shift+T',
        available: repository,
        run: () => this.show('tag'),
      },
      {
        identifier: 'stash.save',
        title: 'Stash changes…',
        group: 'Changes',
        icon: 'stash',
        shortcut: 'Mod+Shift+S',
        available: repository,
        run: () => this.show('stash'),
      },
      {
        identifier: 'gitflow.next',
        title: 'Git flow…',
        group: 'Branches',
        icon: 'gitFlow',
        available: repository,
        run: () => this.gitFlow(),
      },
      {
        identifier: 'sequence.continue',
        title: 'Continue the operation in progress',
        group: 'Branches',
        icon: 'play',
        available: () => !!this.session?.workingCopy().sequence,
        run: () => void this.continueSequence(),
      },
      {
        identifier: 'sequence.abort',
        title: 'Abort the operation in progress',
        group: 'Branches',
        icon: 'stop',
        available: () => !!this.session?.workingCopy().sequence,
        run: () => void this.abortSequence(),
      },
      {
        identifier: 'remote.open',
        title: 'Open on the hosting site',
        group: 'Remote',
        icon: 'globe',
        available: repository,
        run: () => void this.openRemote(),
      },
      {
        identifier: 'repository.finder',
        title: 'Show in ' + FILE_MANAGER,
        group: 'Repository',
        icon: 'finder',
        available: repository,
        run: () => void this.finder(),
      },
      {
        identifier: 'repository.terminal',
        title: 'Open in Terminal',
        group: 'Repository',
        icon: 'terminal',
        available: repository,
        run: () => void this.terminal(),
      },
      {
        identifier: 'safety.undo',
        title: 'Undo the last destructive action',
        group: 'Changes',
        icon: 'undo',
        available: repository,
        run: () => void this.undoLatest(),
      },
    ];
  }

  private show(kind: DialogKind, data: Record<string, unknown> = {}): void {
    if (this.id) {
      this.dialogs.show(kind, this.id, data);
    }
  }

  showDialog(kind: DialogKind, data: Record<string, unknown> = {}): void {
    this.show(kind, data);
  }

  /** Opens a dialog that needs no repository: clone, create, scan. */
  showDialogGlobal(kind: DialogKind, data: Record<string, unknown> = {}): void {
    this.dialogs.show(kind, '', data);
  }

  showView(view: RepositoryView): void {
    this.session?.view.set(view);
  }

  toggleAppearance(): void {
    this.theme.setPreference(this.theme.appearance() === 'dark' ? 'light' : 'dark');
  }

  refresh(): void {
    const session = this.session;
    if (session) {
      void session.refreshWorkingCopy();
      void session.refreshReferences();
      void session.refreshStashes();
      void session.refreshRemotes();
    }
  }

  commit(): void {
    const session = this.session;
    if (session) {
      session.view.set('status');
      session.focusCommitBox.update((count) => count + 1);
    }
  }

  async openRepository(): Promise<void> {
    const path = await this.operations.run('Open a repository', () =>
      Dialogs.PickFolder('Open a repository', ''),
    );
    if (path) {
      await this.workspace.add(path);
    }
  }

  async stageAll(): Promise<void> {
    const id = this.id;
    const { Service } = await import('@backend/features/workingcopy');
    await this.operations.run('Stage all', () => Service.StageAll(id));
  }

  async fetch(): Promise<void> {
    const id = this.id;
    await this.operations.runOutcome('Fetch', () =>
      SynchronizationService.Fetch(id, { remote: '', prune: false, tags: false }, false),
    );
  }

  gitFlow(): void {
    const suggestion = this.session?.gitFlow();
    this.show('gitFlow', { suggestion });
  }

  async continueSequence(): Promise<void> {
    const id = this.id;
    await this.operations.runOutcome('Continue', () => IntegrationService.Continue(id));
  }

  async skipSequence(): Promise<void> {
    const id = this.id;
    await this.operations.runOutcome('Skip', () => IntegrationService.Skip(id));
  }

  async abortSequence(): Promise<void> {
    const confirmed = await this.dialogs.confirm({
      title: 'Abort?',
      message:
        'Everything goes back to how it was before the operation started. Resolutions made so far are lost.',
      confirm: 'Abort',
      danger: true,
    });
    if (confirmed) {
      const id = this.id;
      await this.operations.runOutcome('Abort', () => IntegrationService.Abort(id));
    }
  }

  async openRemote(): Promise<void> {
    const remote = this.session?.remotes()[0];
    if (!remote?.webUrl) {
      this.operations.notify(
        'info',
        'No hosting site',
        'This repository has no remote with a web page.',
      );
      return;
    }
    await this.operations.run('Open on the hosting site', () =>
      EditorsService.OpenAddress(remote.webUrl),
    );
  }

  async finder(): Promise<void> {
    const repository = this.workspace.active();
    if (repository) {
      await this.operations.run('Show in ' + FILE_MANAGER, () =>
        EditorsService.Reveal(repository.path),
      );
    }
  }

  async terminal(): Promise<void> {
    const id = this.id;
    await this.operations.run('Open in Terminal', () => ApplicationService.OpenTerminal(id));
  }

  /** Checks out a reference, offering stash or discard when local changes are in the way. */
  async checkout(reference: string, track = false): Promise<void> {
    const id = this.id;
    try {
      await ReferencesService.Checkout(id, { reference, localChanges: '', track }, false);
    } catch (error) {
      const { readFailure } = await import('@core/runtime/failure');
      const failure = readFailure(error);
      if (failure.kind === 'wouldOverwrite') {
        this.show('checkout', { reference, track, message: failure.message });
        return;
      }
      this.operations.fail('Checkout', failure);
    }
  }

  /**
   * Runs a destructive action and shows a toast with an Undo button when the
   * action kept a safety copy. An older copy is never offered: undoing it
   * would bring back something else.
   */
  async runUndoable<T>(
    repositoryId: string,
    operation: string,
    title: string,
    call: () => Promise<T>,
  ): Promise<T | undefined> {
    const latest = () => SafetyService.Latest(repositoryId).catch(() => undefined);
    const before = await latest();
    const result = await this.operations.run(operation, call);
    if (result === undefined) return undefined;
    const entry = await latest();
    if (entry?.id && entry.id !== before?.id) {
      this.operations.notify('info', title, 'Kept a safety copy.', {
        action: {
          label: 'Undo',
          run: () => void this.operations.runOutcome('Undo', () => SafetyService.Undo(entry.id)),
        },
      });
    }
    return result;
  }

  async undoLatest(): Promise<void> {
    const id = this.id;
    const entry = await SafetyService.Latest(id);
    if (!entry?.id) {
      this.operations.notify(
        'info',
        'Nothing to undo',
        'No safety copy is kept for this repository.',
      );
      return;
    }
    const confirmed = await this.dialogs.confirm({
      title: 'Undo?',
      message: `Restore "${entry.name}" (${shortHash(entry.object)}).`,
      confirm: 'Undo',
    });
    if (confirmed) {
      await this.operations.runOutcome('Undo', () => SafetyService.Undo(entry.id));
    }
  }

  /** Runs a write that returns an outcome, with the command preview first when asked. */
  async withPreview(
    title: string,
    call: (preview: boolean) => Promise<Outcome>,
    destructive = false,
  ): Promise<boolean> {
    if (this.settings.bool('safety.previewCommands') && destructive) {
      const preview = await this.operations.runOutcome(title, () => call(true));
      if (!preview) {
        return false;
      }
      const confirmed = await this.dialogs.confirm({
        title,
        message: 'These commands will run:',
        details: (preview.planned ?? []).map(
          (command) => 'git ' + (command.arguments ?? []).join(' '),
        ),
        confirm: title,
        danger: true,
      });
      if (!confirmed) {
        return false;
      }
    }
    const outcome = await this.operations.runOutcome(title, () => call(false));
    return !!outcome;
  }
}
