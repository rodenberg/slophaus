import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { SearchQuery } from '@backend/domain';
import { Service as HistoryService } from '@backend/features/history';
import { OperationsStore } from '@core/operations/operations-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { CommitDetailsView } from '@features/history-view/commit-details';
import { CommitList } from '@features/history-view/commit-list';
import { Icon } from '@shared/icon';

const KINDS: { id: string; label: string }[] = [
  { id: 'message', label: 'Message' },
  { id: 'author', label: 'Author' },
  { id: 'file', label: 'File name' },
  { id: 'content', label: 'File content' },
  { id: 'hash', label: 'Hash' },
];

/**
 * Search (mockup 08): a query with its kind and filters; results in the
 * commit list without the graph, details below. The last query is kept per
 * repository.
 */
@Component({
  selector: 'app-search-view',
  imports: [FormsModule, CommitList, CommitDetailsView, Icon],
  template: `
    <div class="panel results">
      <div class="query">
        <app-icon name="search" />
        <input
          class="text-input"
          placeholder="Search commits"
          [(ngModel)]="text"
          (keydown.enter)="search()"
          autofocus
        />
        <span class="muted">{{ status() }}</span>
      </div>
      <div class="kinds">
        @for (kind of kinds; track kind.id) {
          <button
            type="button"
            class="button small"
            [class.primary]="query().kind === kind.id"
            (click)="setKind(kind.id)"
          >
            {{ kind.label }}
          </button>
        }
        <span class="divider"></span>
        <label
          ><input type="checkbox" class="checkbox" [(ngModel)]="allBranches" /> All branches</label
        >
        <label><input type="checkbox" class="checkbox" [(ngModel)]="matchCase" /> Match case</label>
        <label
          ><input type="checkbox" class="checkbox" [(ngModel)]="regular" /> Regular
          expression</label
        >
      </div>
      <div class="filters">
        <input
          class="text-input"
          placeholder="Author"
          [(ngModel)]="author"
          (keydown.enter)="search()"
        />
        <input
          class="text-input"
          placeholder="Since (2026-01-01, 2 weeks ago)"
          [(ngModel)]="since"
          (keydown.enter)="search()"
        />
        <input
          class="text-input"
          placeholder="Until"
          [(ngModel)]="until"
          (keydown.enter)="search()"
        />
        <input
          class="text-input"
          placeholder="Path"
          [(ngModel)]="path"
          (keydown.enter)="search()"
        />
        <button type="button" class="button primary" (click)="search()">Search</button>
      </div>
      <app-commit-list [session]="session()" [hashes]="results()" />
    </div>
    <div class="panel details">
      @if (selected().length) {
        <div class="details-bar">
          <button type="button" class="button small" (click)="session().showCommit(selected()[0])">
            Show in History
          </button>
        </div>
        <app-commit-details [session]="session()" [hashes]="selected()" />
      } @else {
        <div class="empty">Results show here.</div>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 8px;
      min-height: 0;
    }
    .panel {
      display: flex;
      flex-direction: column;
      min-height: 0;
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-background);
    }
    .results {
      flex: 1 1 50%;
    }
    .details {
      flex: 1 1 50%;
    }
    .details > app-commit-details {
      flex: 1;
      min-height: 0;
    }
    .query,
    .kinds,
    .filters {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
    }
    .query input {
      flex: 1;
      height: 32px;
      font-size: var(--text-md);
    }
    .filters {
      border-bottom: 1px solid var(--color-border);
    }
    .filters input {
      flex: 1;
      height: 28px;
    }
    .kinds label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .divider {
      width: 1px;
      height: 18px;
      background: var(--color-border);
    }
    app-commit-list {
      flex: 1;
    }
    .details-bar {
      display: flex;
      justify-content: flex-end;
      padding: 6px 10px;
      border-bottom: 1px solid var(--color-border);
    }
    .empty {
      padding: 24px;
      color: var(--color-text-subtle);
    }
  `,
})
export class SearchView {
  readonly session = input.required<RepositorySession>();
  private readonly operations = inject(OperationsStore);
  protected readonly kinds = KINDS;
  protected readonly results = signal<string[]>([]);
  protected readonly status = signal('');
  protected readonly query = signal<SearchQuery>({
    text: '',
    kind: 'message',
    allBranches: false,
    author: '',
    since: '',
    until: '',
    path: '',
    matchCase: false,
    regularSyntax: false,
    limit: 500,
  });
  protected text = '';
  protected author = '';
  protected since = '';
  protected until = '';
  protected path = '';
  protected allBranches = false;
  protected matchCase = false;
  protected regular = false;

  protected readonly selected = computed(() =>
    this.session()
      .selectedCommits()
      .filter((hash) => this.results().includes(hash)),
  );

  constructor() {
    queueMicrotask(() => {
      const stored = localStorage.getItem('slophaus.search.' + this.session().repositoryId);
      if (stored) {
        const query = JSON.parse(stored) as SearchQuery;
        this.query.set(query);
        this.text = query.text;
        this.author = query.author;
        this.path = query.path;
      }
    });
  }

  protected setKind(kind: string): void {
    this.query.update((query) => ({ ...query, kind }));
    if (this.text.trim()) void this.search();
  }

  protected async search(): Promise<void> {
    const query: SearchQuery = {
      ...this.query(),
      text: this.text.trim(),
      author: this.author.trim(),
      since: this.since.trim(),
      until: this.until.trim(),
      path: this.path.trim(),
      allBranches: this.allBranches,
      matchCase: this.matchCase,
      regularSyntax: this.regular,
    };
    this.query.set(query);
    localStorage.setItem('slophaus.search.' + this.session().repositoryId, JSON.stringify(query));
    const started = performance.now();
    this.status.set('Searching…');
    const commits =
      (await this.operations.run('Search', () =>
        HistoryService.Search(this.session().repositoryId, query),
      )) ?? [];
    this.session().remember(commits);
    this.results.set(commits.map((commit) => commit.hash));
    this.status.set(
      `${commits.length} ${commits.length === 1 ? 'result' : 'results'} in ${Math.round(performance.now() - started)} ms`,
    );
    if (commits.length) {
      this.session().selectedCommits.set([commits[0].hash]);
    }
  }
}
