import {
  Component,
  computed,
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
import { Service as ReferencesService } from '@backend/features/references';
import { Service as SecretScanService, type Report } from '@backend/features/secretscan';
import { Service as SettingsService } from '@backend/features/settings';
import { Service as SynchronizationService } from '@backend/features/synchronization';
import { Service as WorkingCopyService, type Identity } from '@backend/features/workingcopy';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { Avatar } from '@shared/avatar';
import { Icon } from '@shared/icon';
import { SecretWarning } from './secret-warning';

const SCAN_DELAY = 300;
const PUSH_SETTING = 'synchronization.pushAfterCommit';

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
  /** Whether "Push" starts checked: the repository's override, else the global setting. */
  private readonly pushByDefault = signal(false);
  /** Probable secrets in the staged changes; undefined when there are none. */
  protected readonly secrets = signal<Report | undefined>(undefined);
  private scanTimer: ReturnType<typeof setTimeout> | undefined;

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

  constructor() {
    effect(() => {
      const id = this.session().repositoryId;
      void WorkingCopyService.Identity(id).then((identity) => this.identity.set(identity));
      untracked(() => this.message.set(this.drafts.get(id) ?? ''));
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
    const report = await SecretScanService.ScanStaged(this.session().repositoryId).catch(
      () => undefined,
    );
    const found = report && (report.findings?.length ?? 0) > 0 ? report : undefined;
    this.secrets.set(found);
    return found;
  }

  protected edit(value: string): void {
    this.message.set(value);
    this.drafts.set(this.session().repositoryId, value);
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
      if (!this.message().trim()) {
        this.edit((await WorkingCopyService.LastCommitMessage(id).catch(() => '')) ?? '');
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
    const id = this.session().repositoryId;
    const branch = this.branch();
    // Asked once per stay on a protected branch: later commits there go
    // straight through until the repository is on another branch.
    if (
      branch &&
      !this.amend() &&
      this.session().confirmedProtectedBranch() !== branch &&
      (await ReferencesService.IsProtected(id, branch))
    ) {
      const confirmed = await this.dialogs.confirm({
        title: `Commit to ${branch}?`,
        message: `${branch} is a protected branch. Most teams commit to a feature branch and merge. You won't be asked again until you switch to another branch and come back.`,
        confirm: 'Commit anyway',
      });
      if (!confirmed) return;
      this.session().confirmedProtectedBranch.set(branch);
    }
    if (this.settings.get('commit.scanForSecrets') !== 'false' && this.stagedCount() > 0) {
      const report = await this.scan();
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
          message: this.message(),
          amend: this.amend(),
          signOff: this.signOff(),
          skipHooks: this.skipHooks(),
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
    this.edit('');
    this.amend.set(false);
    const push = this.push();
    this.push.set(this.pushByDefault());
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
