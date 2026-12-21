import { Component, computed, effect, inject, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Commit } from '@backend/domain';
import { Service as HistoryService } from '@backend/features/history';
import { RepositoryActions } from '@core/commands/repository-actions';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { formatShortcut } from '@core/shortcuts/shortcut-format';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { shortHash } from '@shared/format';
import { Icon, type IconName } from '@shared/icon';

type Scope = 'all' | 'branches' | 'commits' | 'files' | 'repositories' | 'commands';

interface Entry {
  key: string;
  scope: Scope;
  title: string;
  detail: string;
  icon: IconName;
  shortcut?: string;
  run: () => void;
  second?: { label: string; run: () => void };
}

const LIMIT_PER_SCOPE = 8;

/**
 * Mod+K (mockup 17): branches, tags, commits by subject and hash, files,
 * repositories and commands in one field, with tabs to narrow. Enter runs
 * the default action, Mod+Enter the second one.
 */
@Component({
  selector: 'app-command-palette',
  imports: [FormsModule, Icon],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  templateUrl: './command-palette.html',
  styleUrl: './command-palette.css',
})
export class CommandPalette {
  readonly closed = output<void>();
  private readonly registry = inject(CommandRegistry);
  private readonly workspace = inject(WorkspaceStore);
  private readonly sessions = inject(SessionsStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly query = signal('');
  protected readonly scope = signal<Scope>('all');
  protected readonly cursor = signal(0);
  protected readonly commits = signal<Commit[]>([]);
  protected readonly scopes: { id: Scope; label: string }[] = [
    { id: 'all', label: 'All' },
    { id: 'branches', label: 'Branches' },
    { id: 'commits', label: 'Commits' },
    { id: 'files', label: 'Files' },
    { id: 'repositories', label: 'Repositories' },
    { id: 'commands', label: 'Commands' },
  ];
  private timer: ReturnType<typeof setTimeout> | undefined;

  private readonly session = computed(() =>
    this.workspace.activeId() ? this.sessions.session(this.workspace.activeId()) : undefined,
  );

  constructor() {
    effect(() => {
      const text = this.query().trim();
      const session = this.session();
      clearTimeout(this.timer);
      if (!session || text.length < 2) {
        this.commits.set([]);
        return;
      }
      this.timer = setTimeout(async () => {
        const kind = /^[0-9a-f]{4,40}$/i.test(text) ? 'hash' : 'message';
        const commits = await HistoryService.Search(session.repositoryId, {
          text,
          kind,
          allBranches: true,
          author: '',
          since: '',
          until: '',
          path: '',
          matchCase: false,
          regularSyntax: false,
          limit: LIMIT_PER_SCOPE,
        }).catch(() => []);
        session.remember(commits ?? []);
        this.commits.set(commits ?? []);
      }, 200);
    });
  }

  protected readonly entries = computed<Entry[]>(() => {
    const text = this.query().trim().toLowerCase();
    const scope = this.scope();
    const matches = (value: string) => !text || value.toLowerCase().includes(text);
    const take = (list: Entry[]) => list.slice(0, scope === 'all' ? LIMIT_PER_SCOPE : 100);
    const session = this.session();
    const entries: Entry[] = [];

    if ((scope === 'all' || scope === 'branches') && session) {
      entries.push(
        ...take(
          (session.references().references ?? [])
            .filter((reference) => matches(reference.name))
            .map((reference) => ({
              key: reference.fullName,
              scope: 'branches' as Scope,
              title: reference.name,
              detail:
                reference.kind === 'tag'
                  ? 'Tag'
                  : reference.kind === 'remote'
                    ? 'Remote branch'
                    : reference.current
                      ? 'Current branch'
                      : 'Branch',
              icon: (reference.kind === 'tag'
                ? 'tag'
                : reference.kind === 'remote'
                  ? 'cloud'
                  : 'branch') as IconName,
              run: () => session.showCommit(reference.commit),
              second:
                reference.kind !== 'tag'
                  ? {
                      label: 'Check out',
                      run: () =>
                        void this.actions.checkout(reference.name, reference.kind === 'remote'),
                    }
                  : undefined,
            })),
        ),
      );
    }
    if ((scope === 'all' || scope === 'commits') && session) {
      entries.push(
        ...this.commits().map((commit) => ({
          key: commit.hash,
          scope: 'commits' as Scope,
          title: commit.subject,
          detail: `${shortHash(commit.hash)} · ${commit.author.name}`,
          icon: 'commit' as IconName,
          run: () => session.showCommit(commit.hash),
          second: {
            label: 'Copy hash',
            run: () => void navigator.clipboard.writeText(commit.hash),
          },
        })),
      );
    }
    if ((scope === 'all' || scope === 'files') && session) {
      const workingCopy = session.workingCopy();
      const paths = [
        ...new Set(
          [...(workingCopy.unstaged ?? []), ...(workingCopy.staged ?? [])].map(
            (entry) => entry.path,
          ),
        ),
      ];
      entries.push(
        ...take(
          paths.filter(matches).map((path) => ({
            key: 'file:' + path,
            scope: 'files' as Scope,
            title: path,
            detail: 'Changed file',
            icon: 'file' as IconName,
            run: () => {
              session.view.set('status');
              session.statusSelection.set({
                path,
                previousPath: '',
                area: 'unstaged',
                status: 'modified',
              });
            },
            second: {
              label: 'Blame',
              run: () => {
                session.blameTarget.set({
                  path,
                  commit: '',
                  returnTo: 'status',
                });
                session.view.set('blame');
              },
            },
          })),
        ),
      );
    }
    if (scope === 'all' || scope === 'repositories') {
      entries.push(
        ...take(
          this.workspace
            .repositories()
            .filter((repository) => matches(repository.name) || matches(repository.path))
            .map((repository) => ({
              key: 'repository:' + repository.id,
              scope: 'repositories' as Scope,
              title: repository.name,
              detail: repository.path,
              icon: 'folder' as IconName,
              run: () => void this.workspace.open(repository.id),
            })),
        ),
      );
    }
    if (scope === 'all' || scope === 'commands') {
      entries.push(
        ...take(
          this.registry
            .available()
            .filter((command) => matches(command.title) || matches(command.group))
            .map((command) => ({
              key: 'command:' + command.identifier,
              scope: 'commands' as Scope,
              title: command.title,
              detail: command.group,
              icon: command.icon ?? 'command',
              shortcut: command.shortcut,
              run: () => command.run(),
            })),
        ),
      );
    }
    return entries;
  });

  protected format(shortcut: string): string {
    return formatShortcut(shortcut).join('');
  }

  protected keydown(event: KeyboardEvent): void {
    const entries = this.entries();
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      this.cursor.set(Math.min(entries.length - 1, this.cursor() + 1));
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      this.cursor.set(Math.max(0, this.cursor() - 1));
    } else if (event.key === 'Enter') {
      event.preventDefault();
      const entry = entries[this.cursor()];
      if (entry) this.choose(entry, event.metaKey || event.ctrlKey);
    } else if (event.key === 'Tab') {
      event.preventDefault();
      const index = this.scopes.findIndex((scope) => scope.id === this.scope());
      this.scope.set(
        this.scopes[(index + (event.shiftKey ? -1 : 1) + this.scopes.length) % this.scopes.length]
          .id,
      );
      this.cursor.set(0);
    }
  }

  protected choose(entry: Entry, second = false): void {
    this.closed.emit();
    if (second && entry.second) entry.second.run();
    else entry.run();
  }

  protected setQuery(value: string): void {
    this.query.set(value);
    this.cursor.set(0);
  }
}
