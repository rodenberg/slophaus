import { Component, computed, effect, input, output, signal } from '@angular/core';
import type { FileChange, Hunk } from '@backend/domain';
import { byteSize } from '../format';
import { drawHunk, hunkContext, splitRows, type DrawnLine } from './diff-model';

/** An action on a hunk, or on the selected lines of it. */
export interface HunkAction {
  action: string;
  hunkIndex: number;
  hunk: Hunk;
  lines: number[];
}

/** A button a diff offers per hunk and for selected lines. */
export interface DiffAction {
  action: string;
  label: string;
  tone?: 'danger';
}

/**
 * A file's diff, unified or side by side, with changed words highlighted.
 * Clicking a line number selects that line; shift extends the selection
 * within the hunk. The parent decides which actions apply (stage, unstage,
 * discard, reverse) and receives them with the hunk and the lines.
 */
@Component({
  selector: 'app-diff-view',
  templateUrl: './diff-view.html',
  styleUrl: './diff-view.css',
})
export class DiffView {
  readonly change = input<FileChange | undefined>();
  readonly mode = input<'unified' | 'split'>('unified');
  readonly actions = input<DiffAction[]>([]);
  readonly highlight = input(true);
  readonly fontSize = input(12);
  readonly acted = output<HunkAction>();
  readonly forced = output<void>();

  protected readonly selection = signal<{ hunk: number; lines: number[] } | undefined>(undefined);
  private anchor: { hunk: number; line: number } | undefined;

  protected readonly hunks = computed(() =>
    (this.change()?.hunks ?? []).map((hunk, index) => {
      const lines = drawHunk(hunk, this.highlight());
      return {
        index,
        hunk,
        context: hunkContext(hunk.header),
        lines,
        rows: splitRows(lines),
      };
    }),
  );

  protected readonly selectedCount = computed(() => this.selection()?.lines.length ?? 0);
  protected readonly byteSize = byteSize;

  constructor() {
    effect(() => {
      this.change();
      this.selection.set(undefined);
      this.anchor = undefined;
    });
  }

  protected isSelected(hunk: number, line: number): boolean {
    const selection = this.selection();
    return !!selection && selection.hunk === hunk && selection.lines.includes(line);
  }

  protected select(event: MouseEvent, hunkIndex: number, drawn: DrawnLine): void {
    if (drawn.line.kind === 'context' || this.actions().length === 0) {
      return;
    }
    const hunk = this.hunks()[hunkIndex];
    const current = this.selection();
    if (event.shiftKey && this.anchor && this.anchor.hunk === hunkIndex) {
      const [from, to] = [
        Math.min(this.anchor.line, drawn.index),
        Math.max(this.anchor.line, drawn.index),
      ];
      const lines = hunk.lines
        .filter((line) => line.index >= from && line.index <= to && line.line.kind !== 'context')
        .map((line) => line.index);
      this.selection.set({ hunk: hunkIndex, lines });
      return;
    }
    this.anchor = { hunk: hunkIndex, line: drawn.index };
    if (current && current.hunk === hunkIndex && (event.metaKey || event.ctrlKey)) {
      const lines = current.lines.includes(drawn.index)
        ? current.lines.filter((line) => line !== drawn.index)
        : [...current.lines, drawn.index];
      this.selection.set(lines.length ? { hunk: hunkIndex, lines } : undefined);
      return;
    }
    if (
      current &&
      current.hunk === hunkIndex &&
      current.lines.length === 1 &&
      current.lines[0] === drawn.index
    ) {
      this.selection.set(undefined);
      return;
    }
    this.selection.set({ hunk: hunkIndex, lines: [drawn.index] });
  }

  protected act(action: string, hunkIndex: number, onlySelection: boolean): void {
    const hunk = this.hunks()[hunkIndex];
    const lines = onlySelection ? (this.selection()?.lines ?? []) : [];
    this.acted.emit({ action, hunkIndex, hunk: hunk.hunk, lines });
    this.selection.set(undefined);
  }

  protected actOnSelection(action: string): void {
    const selection = this.selection();
    if (selection) {
      this.act(action, selection.hunk, true);
    }
  }

  protected prefix(kind: string): string {
    return kind === 'addition' ? '+' : kind === 'deletion' ? '−' : ' ';
  }
}
