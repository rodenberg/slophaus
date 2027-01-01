import {
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  inject,
  input,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ApplicationService } from '@backend/app';
import { Service as CommitMessageService } from '@backend/features/commitmessage';
import { Service as ReferencesService } from '@backend/features/references';
import { Service as SecretScanService, type Report } from '@backend/features/secretscan';
import { Service as SettingsService } from '@backend/features/settings';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { Service as WorkingCopyService, type Identity } from '@backend/features/workingcopy';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { readFailure } from '@core/runtime/failure';
import { SettingsStore } from '@core/settings/settings-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { Avatar } from '@shared/avatar';
import { Icon } from '@shared/icon';
import { SecretWarning } from './secret-warning';

const SCAN_DELAY = 300;
/**
 * How long the staged changes stay the same before the model is asked: files
 * are often staged one after another. The box shows the wait as writing.
 */
const GENERATE_DELAY = 1200;
const PUSH_SETTING = 'synchronization.pushAfterCommit';

interface CommitChoices {
  amend: boolean;
  signOff: boolean;
  skipHooks: boolean;
}

/**
 * The commit box (section 6.7): message, author, a length counter marked at
 * 50 and 72, recent messages, the template, options, and a button that says
 * what it will do. Mod+Enter commits.
 */
@Component({
  selector: 'app-commit-box',
  imports: [FormsModule, Avatar, Icon, SecretWarning],
  templateUrl: './commit-box.html',
  styleUrl: './commit-box.css',
})
export class CommitBox {
  readonly session = input.required<RepositorySession>();
  private readonly settings = inject(SettingsStore);
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  private readonly contextMenu = inject(ContextMenuStore);
  private readonly textarea = viewChild.required<ElementRef<HTMLTextAreaElement>>('messageField');

  protected readonly message = signal('');
  protected readonly amend = signal(false);
  protected readonly push = signal(false);
  protected readonly signOff = signal(false);
  protected readonly skipHooks = signal(false);
  protected readonly identity = signal<Identity | undefined>(undefined);
  protected readonly busy = signal(false);
  private readonly drafts = new Map<string, string>();
  /** The boxes ticked for each repository: an amend meant for one must not
   * rewrite the last commit of another. */
  private readonly choices = new Map<string, CommitChoices>();
  private shown: string | undefined;
  /** Whether "Push" starts checked: the repository's override, else the global setting. */
  private readonly pushByDefault = signal(false);
  /** Probable secrets in the staged changes; undefined when there are none. */
  protected readonly secrets = signal<Report | undefined>(undefined);
  private scanTimer: ReturnType<typeof setTimeout> | undefined;

  protected readonly generating = signal(false);
  private generation: ReturnType<typeof CommitMessageService.Generate> | undefined;
  private generateTimer: ReturnType<typeof setTimeout> | undefined;
  /** Counts the checks of what is staged: only the newest one's answer counts. */
  private stagedCheck = 0;
  /** Per repository: the message last generated, which may be replaced unasked. */
  private readonly generated = new Map<string, string>();
  /** Per repository: the staged changes last generated for automatically. */
  private readonly generatedFor = new Map<string, string>();
  private readonly modelConfigured = computed(
    () => this.settings.get('assistant.model').trim() !== '',
  );
  private readonly autoGenerate = computed(
    () => this.modelConfigured() && this.settings.bool('commit.autoGenerateMessage'),
  );

  protected readonly subjectLength = computed(() => this.message().split('\n')[0].length);
  protected readonly subjectGuide = computed(
    () => this.settings.number('commit.subjectGuide') || 50,
  );
  protected readonly stagedCount = computed(
    () => (this.session().workingCopy().staged ?? []).length,
  );
  protected readonly upstream = computed(() => this.session().workingCopy().upstream);
  protected readonly branch = computed(() => this.session().references().branch);
  protected readonly merging = computed(
    () => this.session().workingCopy().sequence?.kind === 'merge',
  );

  protected readonly buttonLabel = computed(() => {
    const count = this.stagedCount();
    let label = this.amend()
      ? 'Amend the last commit'
      : this.merging() && count === 0
        ? 'Commit the merge'
        : `Commit ${count} ${count === 1 ? 'file' : 'files'}`;
    if (this.push()) label += ' and push';
    return label;
  });

  protected readonly canCommit = computed(
    () =>
      !this.busy() &&
      this.message().trim().length > 0 &&
      (this.stagedCount() > 0 || this.amend() || this.merging()),
  );

  protected readonly canGenerate = computed(
    () => this.modelConfigured() && !this.busy() && (this.stagedCount() > 0 || this.amend()),
  );
  protected readonly generateHint = computed(() => {
    if (!this.modelConfigured()) {
      return 'Configure a model or persona under Settings, AI model, to enable generating commit messages';
    }
    if (this.generating()) return 'Stop generating';
    if (this.stagedCount() === 0 && !this.amend()) return 'Stage changes to generate a message';
    return `Write a commit message with ${this.settings.get('assistant.model')}`;
  });

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.stagedCheck++;
      this.cancelGeneration();
    });
    // A request belongs to one repository: leaving it drops the request, and
    // lets the automatic one run again on return.
    effect((onCleanup) => {
      const id = this.session().repositoryId;
      onCleanup(() => {
        if (!untracked(this.generating)) return;
        this.generatedFor.delete(id);
        this.cancelGeneration();
      });
    });
    // Drafts a message by itself when the setting is on and what is staged
    // changes. A message the user wrote is never replaced.
    effect(() => {
      this.session().workingCopy();
      if (this.autoGenerate()) {
        void this.generateAutomatically();
      } else if (!this.generation) {
        this.cancelGeneration();
      }
    });
    effect(() => {
      const id = this.session().repositoryId;
      void WorkingCopyService.Identity(id).then((identity) => this.identity.set(identity));
      untracked(() => this.show(id));
    });
    // The push default follows the settings, also when they change while the
    // box is open; a repository can override the global choice.
    effect(() => {
      const id = this.session().repositoryId;
      const global = this.settings.bool(PUSH_SETTING);
      void SettingsService.RepositoryValues(id)
        .catch(() => ({}) as Record<string, string>)
        .then((values) => {
          const override = (values ?? {})[PUSH_SETTING];
          const value = override === undefined || override === '' ? global : override === 'true';
          this.pushByDefault.set(value);
          this.push.set(value);
        });
    });
    // Scans the staged changes for secrets whenever they change.
    effect(() => {
      this.session().workingCopy();
      const enabled = this.settings.get('commit.scanForSecrets') !== 'false';
      clearTimeout(this.scanTimer);
      if (!enabled || this.stagedCount() === 0) {
        this.secrets.set(undefined);
        return;
      }
      this.scanTimer = setTimeout(() => void this.scan(), SCAN_DELAY);
    });
    effect(() => {
      if (this.session().focusCommitBox() > 0) {
        queueMicrotask(() => this.textarea().nativeElement.focus());
      }
    });
    effect(() => {
      const sequence = this.session().workingCopy().sequence;
      if (sequence?.message && !this.message()) {
        this.message.set(sequence.message.replace(/^#.*$/gm, '').trim());
      }
    });
  }

  private async scan(): Promise<Report | undefined> {
    return this.scanRepository(this.session().repositoryId);
  }

  private async scanRepository(id: string): Promise<Report | undefined> {
    const report = await SecretScanService.ScanStaged(id).catch(() => undefined);
    const found = report && (report.findings?.length ?? 0) > 0 ? report : undefined;
    if (this.shown === id) this.secrets.set(found);
    return found;
  }

  /** Puts the draft and the ticked boxes of a repository in the box. */
  private show(id: string): void {
    if (this.shown === id) return;
    if (this.shown !== undefined) {
      this.choices.set(this.shown, {
        amend: this.amend(),
        signOff: this.signOff(),
        skipHooks: this.skipHooks(),
      });
    }
    this.shown = id;
    const choices = this.choices.get(id);
    this.amend.set(choices?.amend ?? false);
    this.signOff.set(choices?.signOff ?? false);
    this.skipHooks.set(choices?.skipHooks ?? false);
    this.message.set(this.drafts.get(id) ?? '');
  }

  protected edit(value: string): void {
    this.message.set(value);
    this.drafts.set(this.session().repositoryId, value);
  }

  /** Typing wins over a message still being generated. */
  protected type(value: string): void {
    this.cancelGeneration();
    this.edit(value);
  }

  /** The button: generates a message, or stops the one on its way. */
  protected async generate(): Promise<void> {
    if (this.generating()) {
      this.cancelGeneration();
      return;
    }
    if (!this.canGenerate()) return;
    if (!this.replaceable()) {
      const confirmed = await this.dialogs.confirm({
        title: 'Replace your message?',
        message: 'The generated message takes the place of what is in the commit box.',
        confirm: 'Replace',
      });
      if (!confirmed) return;
    }
    await this.requestMessage(this.amend());
  }

  private replaceable(): boolean {
    const message = this.message();
    return !message.trim() || message === this.generated.get(this.session().repositoryId);
  }

  private async generateAutomatically(): Promise<void> {
    const id = this.session().repositoryId;
    const check = ++this.stagedCheck;
    const staged = await CommitMessageService.Staged(id).catch(() => undefined);
    if (staged === undefined || check !== this.stagedCheck) return;
    if (!this.autoGenerate() || !this.mayDraft()) return;
    // The working copy is also reported when nothing staged changed: a wait or
    // a request for the same changes goes on.
    if (staged === (this.generatedFor.get(id) ?? '')) return;
    this.cancelGeneration();
    if (!staged) {
      // Everything was unstaged: the draft no longer describes anything.
      this.generatedFor.delete(id);
      this.edit('');
      return;
    }
    this.generatedFor.set(id, staged);
    this.generating.set(true);
    this.generateTimer = setTimeout(() => {
      if (this.mayDraft()) {
        void this.requestMessage(false);
      } else {
        this.generatedFor.delete(id);
        this.cancelGeneration();
      }
    }, GENERATE_DELAY);
  }

  /**
   * Whether a message may be drafted unasked: Git has its own for a merge or a
   * rebase, an amend keeps one, and what the user wrote is never replaced.
   */
  private mayDraft(): boolean {
    return (
      !this.busy() && !this.amend() && !this.session().workingCopy().sequence && this.replaceable()
    );
  }

  private async requestMessage(amend: boolean): Promise<void> {
    this.cancelGeneration();
    const id = this.session().repositoryId;
    const request = CommitMessageService.Generate(id, amend);
    this.generation = request;
    this.generating.set(true);
    try {
      const message = await request;
      if (this.generation !== request || id !== this.session().repositoryId) return;
      this.generated.set(id, message);
      this.edit(message);
    } catch (error) {
      if (this.generation === request) {
        this.operations.fail('Generate commit message', readFailure(error));
      }
    } finally {
      if (this.generation === request) {
        this.generation = undefined;
        this.generating.set(false);
      }
    }
  }

  /** Stops a request on its way, or the wait before one. */
  private cancelGeneration(): void {
    clearTimeout(this.generateTimer);
    const request = this.generation;
    this.generation = undefined;
    this.generating.set(false);
    void request?.cancel();
  }

  protected async toggleAmend(value: boolean): Promise<void> {
    this.amend.set(value);
    const id = this.session().repositoryId;
    if (value) {
      if (await WorkingCopyService.LastCommitPushed(id)) {
        this.operations.notify(
          'info',
          'Already pushed',
          'The last commit is on a remote. Amending it means a force push later.',
        );
      }
      if (this.shown === id && !this.message().trim()) {
        const last = await WorkingCopyService.LastCommitMessage(id).catch(() => '');
        if (this.shown === id) this.edit(last ?? '');
      }
    }
  }

  protected keydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      event.stopPropagation();
      void this.commit();
    }
  }

  protected async commit(): Promise<void> {
    if (!this.canCommit()) return;
    this.stagedCheck++;
    this.cancelGeneration();
    const id = this.session().repositoryId;
    const branch = this.branch();
    // Read now: another repository may be in front once the questions below
    // are answered and the commit is made.
    const session = this.session();
    const message = this.message();
    const amend = this.amend();
    const signOff = this.signOff();
    const skipHooks = this.skipHooks();
    const push = this.push();
    // Asked once per stay on a protected branch: later commits there go
    // straight through until the repository is on another branch.
    if (
      branch &&
      !amend &&
      session.confirmedProtectedBranch() !== branch &&
      (await ReferencesService.IsProtected(id, branch))
    ) {
      const confirmed = await this.dialogs.confirm({
        title: `Commit to ${branch}?`,
        message: `${branch} is a protected branch. Most teams commit to a feature branch and merge. You won't be asked again until you switch to another branch and come back.`,
        confirm: 'Commit anyway',
      });
      if (!confirmed) return;
      session.confirmedProtectedBranch.set(branch);
    }
    if (this.settings.get('commit.scanForSecrets') !== 'false' && this.stagedCount() > 0) {
      const report = await this.scanRepository(id);
      if (report) {
        const findings = report.findings ?? [];
        const confirmed = await this.dialogs.confirm({
          title: `Commit ${findings.length} possible ${findings.length === 1 ? 'secret' : 'secrets'}?`,
          message:
            'These staged changes look like keys, tokens or passwords. Once pushed, a secret stays in the history ' +
            'even after it is deleted, and should be rotated.',
          details: findings.map(
            (finding) =>
              `${finding.path}${finding.line ? ':' + finding.line : ''}  ${finding.rule}  ${finding.excerpt}`,
          ),
          confirm: 'Commit anyway',
          danger: true,
        });
        if (!confirmed) return;
      }
    }
    this.busy.set(true);
    const outcome = await this.operations.runOutcome('Commit', () =>
      WorkingCopyService.Commit(
        id,
        {
          message,
          amend,
          signOff,
          skipHooks,
          sign: '',
          author: '',
          date: '',
          allowEmpty: false,
          paths: [],
        },
        false,
      ),
    );
    this.busy.set(false);
    if (!outcome) return;
    this.generated.delete(id);
    this.generatedFor.delete(id);
    if (this.shown === id) {
      this.edit('');
      this.amend.set(false);
      this.push.set(this.pushByDefault());
    } else {
      this.drafts.delete(id);
      this.choices.delete(id);
    }
    if (push) {
      await this.operations.runOutcome('Push', () => SynchronizationService.PushCurrent(id));
    }
  }

  protected async recentMenu(event: MouseEvent): Promise<void> {
    const messages = (await WorkingCopyService.RecentMessages(this.session().repositoryId)) ?? [];
    this.contextMenu.open(
      event,
      messages.length
        ? messages.map((message) => ({
            title: message.split('\n')[0],
            run: () => this.edit(message),
          }))
        : [{ title: 'No recent messages', disabled: true }],
    );
  }

  protected async template(): Promise<void> {
    const template = await ApplicationService.CommitTemplate(this.session().repositoryId);
    if (template) {
      this.edit(template);
    } else {
      this.operations.notify(
        'info',
        'No template',
        'Set commit.template in Git, or write one in the settings.',
      );
    }
  }

  protected async emptyCommit(): Promise<void> {
    const id = this.session().repositoryId;
    if (!this.message().trim()) return;
    await this.operations.runOutcome('Empty commit', () =>
      WorkingCopyService.Commit(
        id,
        {
          message: this.message(),
          amend: false,
          signOff: this.signOff(),
          skipHooks: this.skipHooks(),
          sign: '',
          author: '',
          date: '',
          allowEmpty: true,
          paths: [],
        },
        false,
      ),
    );
    this.edit('');
  }

  protected moreMenu(event: MouseEvent): void {
    this.contextMenu.open(event, [
      {
        title: 'Commit with no changes (empty commit)',
        disabled: !this.message().trim(),
        run: () => void this.emptyCommit(),
      },
    ]);
  }
}
