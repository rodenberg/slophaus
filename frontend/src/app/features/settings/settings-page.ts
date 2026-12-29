import { Component, computed, inject, output, signal } from '@angular/core';
import { TRASH } from '@core/runtime/desktop-host';
import { FormsModule } from '@angular/forms';
import type { CustomAction } from '@backend/domain';
import { ApplicationService } from '@backend/app';
import { Service as CommitMessageService } from '@backend/features/commitmessage';
import { Service as CustomActionsService } from '@backend/features/customactions';
import { Service as SettingsService } from '@backend/features/settings';
import type { Value } from '@backend/shared/gitconfiguration';
import { OperationsStore } from '@core/operations/operations-store';
import { readFailure } from '@core/runtime/failure';
import {
  AVAILABLE_TOOLBAR_ITEMS,
  TOOLBAR_ITEMS,
  ViewPreferences,
} from '@core/preferences/view-preferences';
import { SettingsStore } from '@core/settings/settings-store';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { formatShortcut, shortcutOf } from '@core/shortcuts/shortcut-format';
import { ThemeStore } from '@core/theme/theme-store';
import { Brand } from '@shared/brand';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';

type Section =
  | 'general'
  | 'appearance'
  | 'toolbar'
  | 'shortcuts'
  | 'git'
  | 'commit'
  | 'diff'
  | 'ai'
  | 'actions'
  | 'tools'
  | 'about';

const SECTIONS: { id: Section; label: string; group: string }[] = [
  { id: 'general', label: 'General', group: 'Slophaus' },
  { id: 'appearance', label: 'Appearance', group: 'Slophaus' },
  { id: 'toolbar', label: 'Toolbar and layout', group: 'Slophaus' },
  { id: 'shortcuts', label: 'Keyboard shortcuts', group: 'Slophaus' },
  { id: 'git', label: 'Git', group: 'Git' },
  { id: 'commit', label: 'Commit', group: 'Git' },
  { id: 'diff', label: 'Diff and merge', group: 'Git' },
  { id: 'ai', label: 'AI model', group: 'Tools' },
  { id: 'actions', label: 'Custom actions', group: 'Tools' },
  { id: 'tools', label: 'External tools', group: 'Tools' },
  { id: 'about', label: 'About', group: 'Application' },
];

const ACCENTS = ['', '#ff8f3f', '#3f86e8', '#27a35a', '#8a5cf0', '#e0517a', '#14a3a8'];

/**
 * Overdrive's settings page with Slophaus's sections (section 7.18): a
 * navigation on the left, one section on the right as cards of rows. Every
 * control applies at once; there is no Save button.
 */
@Component({
  selector: 'app-settings-page',
  imports: [Brand, FormsModule, Icon, IconButton],
  host: { '(document:keydown.escape)': 'closeOnEscape($event)' },
  templateUrl: './settings-page.html',
  styleUrl: './settings-page.css',
})
export class SettingsPage {
  readonly closed = output<void>();
  protected readonly settings = inject(SettingsStore);
  protected readonly theme = inject(ThemeStore);
  protected readonly preferences = inject(ViewPreferences);
  protected readonly registry = inject(CommandRegistry);
  private readonly operations = inject(OperationsStore);
  protected readonly sections = SECTIONS;
  protected readonly trash = TRASH;
  protected readonly accents = ACCENTS;
  protected readonly section = signal<Section>('general');
  protected readonly search = signal('');
  protected readonly gitValues = signal<Value[]>([]);
  protected readonly gitPrograms = signal<string[]>([]);
  protected readonly actions = signal<CustomAction[]>([]);
  protected readonly editing = signal<CustomAction | undefined>(undefined);
  protected readonly recording = signal('');
  protected readonly version = signal('');
  protected readonly dataDirectory = signal('');
  protected readonly models = signal<string[]>([]);
  /** Why the model list could not be read; empty when it could. */
  protected readonly modelsProblem = signal('');
  protected readonly hasApiKey = signal(false);
  protected readonly testing = signal(false);
  /** What the last test said; undefined before one. */
  protected readonly testResult = signal<{ ok: boolean; text: string } | undefined>(undefined);
  protected readonly provider = computed(() => this.settings.get('assistant.provider') || 'delphi');
  /** The server's list, with the chosen name kept when the server is away. */
  protected readonly modelChoices = computed(() => {
    const chosen = this.settings.get('assistant.model');
    const models = this.models();
    return chosen && !models.includes(chosen) ? [chosen, ...models] : models;
  });

  protected readonly title = computed(
    () => SECTIONS.find((item) => item.id === this.section())?.label ?? '',
  );

  protected readonly visibleSections = computed(() => {
    const search = this.search().trim().toLowerCase();
    return SECTIONS.filter((section) => !search || section.label.toLowerCase().includes(search));
  });

  protected readonly lightThemes = computed(() =>
    this.theme.customThemes().filter((theme) => theme.appearance === 'light'),
  );
  protected readonly darkThemes = computed(() =>
    this.theme.customThemes().filter((theme) => theme.appearance === 'dark'),
  );
  protected readonly availableItems = computed(() =>
    AVAILABLE_TOOLBAR_ITEMS.filter(
      (item) =>
        item === 'separator' || item === 'space' || !this.preferences.toolbarItems().includes(item),
    ),
  );

  constructor() {
    void this.loadGit();
    void this.loadActions();
    void this.loadAssistant();
    void ApplicationService.Version().then((version) => this.version.set(version));
    void ApplicationService.DataDirectory().then((directory) => this.dataDirectory.set(directory));
    void SettingsService.GitPrograms().then((programs) => this.gitPrograms.set(programs ?? []));
  }

  protected closeOnEscape(event: Event): void {
    if (!event.defaultPrevented && !this.recording()) this.closed.emit();
  }

  private async loadGit(): Promise<void> {
    this.gitValues.set((await SettingsService.GitConfiguration('').catch(() => [])) ?? []);
  }

  private async loadAssistant(): Promise<void> {
    this.hasApiKey.set(await CommitMessageService.HasAPIKey().catch(() => false));
    await this.loadModels();
  }

  /** Offers the server's models and personas; the name can also be typed. */
  protected async loadModels(): Promise<void> {
    try {
      const models = (await CommitMessageService.Models()) ?? [];
      this.models.set(models);
      this.modelsProblem.set(
        models.length
          ? ''
          : this.provider() === 'delphi'
            ? 'Delphi has no persona. Add one in Delphi.'
            : 'The server offers no model.',
      );
    } catch (error) {
      this.models.set([]);
      this.modelsProblem.set(readFailure(error).message);
    }
  }

  /** A name and an address belong to one kind of server, so both start over. */
  protected async setProvider(provider: string): Promise<void> {
    await this.set('assistant.model', '');
    await this.set('assistant.address', '');
    await this.set('assistant.provider', provider);
    this.testResult.set(undefined);
    this.models.set([]);
    await this.loadModels();
  }

  protected async setAddress(value: string): Promise<void> {
    await this.set('assistant.address', value.trim());
    this.testResult.set(undefined);
    await this.loadModels();
  }

  protected async setModel(value: string): Promise<void> {
    await this.set('assistant.model', value.trim());
    this.testResult.set(undefined);
  }

  protected async test(): Promise<void> {
    this.testing.set(true);
    this.testResult.set(undefined);
    try {
      const reply = await CommitMessageService.Test();
      this.testResult.set({ ok: true, text: `It answered: ${reply}` });
    } catch (error) {
      this.testResult.set({ ok: false, text: readFailure(error).message });
    }
    this.testing.set(false);
  }

  protected async setApiKey(input: HTMLInputElement | null, value: string): Promise<void> {
    await this.operations.run('Save', () => CommitMessageService.SetAPIKey(value));
    if (input) input.value = '';
    await this.loadAssistant();
  }

  private async loadActions(): Promise<void> {
    this.actions.set(
      ((await CustomActionsService.List('').catch(() => [])) ?? []).map(
        (listed) => listed as CustomAction,
      ),
    );
  }

  protected git(key: string): string {
    return this.gitValues().find((value) => value.key === key)?.value ?? '';
  }

  protected async setGit(key: string, value: string): Promise<void> {
    await this.operations.run('Save', () =>
      SettingsService.SetGitConfiguration('', true, key, value.trim()),
    );
    await this.loadGit();
    await this.settings.refresh();
  }

  protected async set(key: string, value: string | boolean | number): Promise<void> {
    await this.operations.run('Save', () => this.settings.set(key, String(value)));
  }

  // Toolbar editor.
  protected moveItem(index: number, step: number): void {
    const items = [...this.preferences.toolbarItems()];
    const target = index + step;
    if (target < 0 || target >= items.length) return;
    [items[index], items[target]] = [items[target], items[index]];
    this.preferences.toolbarItems.set(items);
  }

  protected removeItem(index: number): void {
    this.preferences.toolbarItems.set(
      this.preferences.toolbarItems().filter((_, position) => position !== index),
    );
  }

  protected addItem(item: string): void {
    this.preferences.toolbarItems.set([...this.preferences.toolbarItems(), item]);
  }

  protected resetToolbar(): void {
    this.preferences.toolbarItems.set([...TOOLBAR_ITEMS]);
  }

  // Shortcuts.
  protected format(shortcut: string | undefined): string {
    return shortcut ? formatShortcut(shortcut).join(' ') : 'None';
  }

  protected record(event: KeyboardEvent, identifier: string): void {
    event.preventDefault();
    event.stopPropagation();
    if (event.key === 'Escape') {
      this.recording.set('');
      return;
    }
    const shortcut = shortcutOf(event);
    if (shortcut) {
      this.registry.changeShortcut(identifier, shortcut);
      this.recording.set('');
    }
  }

  protected conflicts(identifier: string, shortcut: string | undefined): boolean {
    return (
      !!shortcut &&
      this.registry
        .commands()
        .some((command) => command.identifier !== identifier && command.shortcut === shortcut)
    );
  }

  // Custom actions.
  protected newAction(): void {
    this.editing.set({
      id: '',
      name: '',
      targets: ['repository'],
      script: '',
      interpreter: '/bin/sh',
      shortcut: '',
      output: 'dialog',
      inMenu: true,
      inToolbar: false,
      confirm: false,
      refresh: true,
    });
  }

  protected toggleTarget(target: string): void {
    const action = this.editing();
    if (!action) return;
    const targets = action.targets ?? [];
    this.editing.set({
      ...action,
      targets: targets.includes(target)
        ? targets.filter((item) => item !== target)
        : [...targets, target],
    });
  }

  protected async saveAction(): Promise<void> {
    const action = this.editing();
    if (!action) return;
    const saved = await this.operations.run('Save action', () => CustomActionsService.Save(action));
    if (saved) {
      this.editing.set(undefined);
      await this.loadActions();
    }
  }

  protected async deleteAction(id: string): Promise<void> {
    await this.operations.run('Delete action', () => CustomActionsService.Delete(id));
    await this.loadActions();
  }

  protected setDensity(value: string): void {
    this.preferences.density.set(value as 'compact' | 'regular' | 'roomy');
  }
}
