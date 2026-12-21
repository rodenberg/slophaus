import {
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import type { Reference } from '@backend/domain';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { WORKING_COPY, type RepositorySession } from '@core/workspace/repository-session';
import { Avatar } from '@shared/avatar';
import { commitDate, shortHash } from '@shared/format';
import { ReferenceLabel, type LabelKind } from '@shared/reference-label';
import { CommitMenus } from './commit-menus';
import { GraphCell } from './graph-cell';

const ROW_HEIGHTS = { compact: 22, regular: 26, roomy: 32 };
const OVERSCAN = 12;
const MAXIMUM_GRAPH_LANES = 12;

interface Label {
  name: string;
  kind: LabelKind;
}

/**
 * The commit list: virtual rows of fixed height with the graph, reference
 * labels, subject, date, author and short hash. Arrow keys move, Shift and
 * Command extend the selection (section 7.6).
 */
@Component({
  selector: 'app-commit-list',
  imports: [GraphCell, ReferenceLabel, Avatar],
  host: { tabindex: '0', '(keydown)': 'keydown($event)' },
  templateUrl: './commit-list.html',
  styleUrl: './commit-list.css',
})
export class CommitList {
  readonly session = input.required<RepositorySession>();
  /** Hashes to list instead of the graph, as in Search. */
  readonly hashes = input<string[] | undefined>(undefined);
  private readonly preferences = inject(ViewPreferences);
  private readonly menus = inject(CommitMenus);
  private readonly viewport = viewChild.required<ElementRef<HTMLElement>>('viewport');

  protected readonly scrollTop = signal(0);
  protected readonly viewportHeight = signal(400);
  protected readonly rowHeight = computed(() => ROW_HEIGHTS[this.preferences.density()]);
  protected readonly shortHash = shortHash;
  protected readonly commitDate = commitDate;
  protected readonly workingCopy = WORKING_COPY;
  private anchor = -1;

  protected readonly order = computed(
    () =>
      this.hashes() ??
      this.session()
        .graphNodes()
        .map((node) => node.hash),
  );
  protected readonly graphed = computed(() => !this.hashes());
  protected readonly lanes = computed(() => {
    if (!this.graphed()) {
      return 0;
    }
    let lanes = 1;
    for (const row of this.session().graphRows()) {
      lanes = Math.max(lanes, row.width);
    }
    return Math.min(lanes, MAXIMUM_GRAPH_LANES);
  });

  protected readonly visible = computed(() => {
    const order = this.order();
    const height = this.rowHeight();
    const first = Math.max(0, Math.floor(this.scrollTop() / height) - OVERSCAN);
    const last = Math.min(
      order.length,
      Math.ceil((this.scrollTop() + this.viewportHeight()) / height) + OVERSCAN,
    );
    const rows = this.session().graphRows();
    const result = [];
    for (let index = first; index < last; index++) {
      const hash = order[index];
      result.push({
        index,
        hash,
        graph: this.graphed() ? rows[index] : undefined,
      });
    }
    return result;
  });

  /** Labels by commit, from the references. */
  protected readonly labels = computed(() => {
    const references = this.session().references();
    const labels = new Map<string, Label[]>();
    const add = (reference: Reference, kind: LabelKind) => {
      const list = labels.get(reference.commit) ?? [];
      list.push({ name: reference.name, kind });
      labels.set(reference.commit, list);
    };
    const locals = new Map<string, Reference>();
    for (const reference of references.references ?? []) {
      if (reference.kind === 'local') {
        locals.set(reference.name, reference);
        add(reference, reference.current ? 'current' : 'local');
      }
    }
    for (const reference of references.references ?? []) {
      if (reference.kind === 'remote') {
        add(reference, 'remote');
      } else if (reference.kind === 'tag') {
        add(reference, 'tag');
      }
    }
    if (references.detached && references.head) {
      const list = labels.get(references.head) ?? [];
      list.unshift({ name: 'HEAD', kind: 'current' });
      labels.set(references.head, list);
    }
    return labels;
  });

  constructor() {
    effect((cleanup) => {
      const element = this.viewport().nativeElement;
      const observer = new ResizeObserver(() => this.viewportHeight.set(element.clientHeight));
      observer.observe(element);
      cleanup(() => observer.disconnect());
    });
    // Keeps the selected commit in view, as when jumping to a reference.
    effect(() => {
      const selected = this.session().selectedCommits();
      const index = selected.length ? this.order().indexOf(selected[selected.length - 1]) : -1;
      if (index >= 0) {
        queueMicrotask(() => this.scrollIntoView(index));
      }
    });
  }

  protected onScroll(): void {
    this.scrollTop.set(this.viewport().nativeElement.scrollTop);
  }

  private scrollIntoView(index: number): void {
    const element = this.viewport().nativeElement;
    const top = index * this.rowHeight();
    if (top < element.scrollTop) {
      element.scrollTop = top;
    } else if (top + this.rowHeight() > element.scrollTop + element.clientHeight) {
      element.scrollTop = top - element.clientHeight + this.rowHeight() * 3;
    }
  }

  protected isSelected(hash: string): boolean {
    return this.session().selectedCommits().includes(hash);
  }

  protected select(event: MouseEvent, index: number, hash: string): void {
    const session = this.session();
    if (event.shiftKey && this.anchor >= 0) {
      const [from, to] = [Math.min(this.anchor, index), Math.max(this.anchor, index)];
      session.selectedCommits.set(
        this.order()
          .slice(from, to + 1)
          .filter((candidate) => candidate !== WORKING_COPY),
      );
      return;
    }
    if (event.metaKey || event.ctrlKey) {
      const selected = session.selectedCommits();
      session.selectedCommits.set(
        selected.includes(hash)
          ? selected.filter((candidate) => candidate !== hash)
          : [...selected, hash],
      );
      return;
    }
    this.anchor = index;
    session.selectedCommits.set([hash]);
  }

  protected keydown(event: KeyboardEvent): void {
    const order = this.order();
    const selected = this.session().selectedCommits();
    const current = selected.length ? order.indexOf(selected[selected.length - 1]) : -1;
    let next = current;
    if (event.key === 'ArrowDown') next = Math.min(order.length - 1, current + 1);
    else if (event.key === 'ArrowUp') next = Math.max(0, current - 1);
    else if (event.key === 'PageDown') next = Math.min(order.length - 1, current + 20);
    else if (event.key === 'PageUp') next = Math.max(0, current - 20);
    else if (
      event.key === 'c' &&
      (event.metaKey || event.ctrlKey) &&
      selected[0] &&
      selected[0] !== WORKING_COPY
    ) {
      void navigator.clipboard.writeText(selected[0]);
      return;
    } else return;
    event.preventDefault();
    if (event.shiftKey && current >= 0) {
      const [from, to] = [
        Math.min(this.anchor < 0 ? current : this.anchor, next),
        Math.max(this.anchor < 0 ? current : this.anchor, next),
      ];
      this.session().selectedCommits.set(
        order.slice(from, to + 1).filter((hash) => hash !== WORKING_COPY),
      );
    } else {
      this.anchor = next;
      this.session().selectedCommits.set([order[next]]);
    }
  }

  protected menu(event: MouseEvent, hash: string): void {
    if (hash === WORKING_COPY) {
      return;
    }
    if (!this.isSelected(hash)) {
      this.session().selectedCommits.set([hash]);
    }
    this.menus.open(event, this.session(), this.session().selectedCommits());
  }
}
