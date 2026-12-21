import type { DiffLine, Hunk } from '@backend/domain';

/** A piece of a line; changed pieces are highlighted inside changed lines. */
export interface LinePiece {
  text: string;
  changed: boolean;
}

/** A line ready to draw: its index in the hunk and its pieces. */
export interface DrawnLine {
  index: number;
  line: DiffLine;
  pieces: LinePiece[];
}

/** A row of the side by side view: the old line left, the new line right. */
export interface SplitRow {
  left?: DrawnLine;
  right?: DrawnLine;
}

const MAXIMUM_HIGHLIGHTED_LENGTH = 1000;

/**
 * Splits a deleted and an added line into pieces, marking what changed
 * between them: the common start and end stay plain.
 */
export function changedPieces(before: string, after: string): [LinePiece[], LinePiece[]] {
  if (before.length > MAXIMUM_HIGHLIGHTED_LENGTH || after.length > MAXIMUM_HIGHLIGHTED_LENGTH) {
    return [[{ text: before, changed: false }], [{ text: after, changed: false }]];
  }
  let start = 0;
  while (start < before.length && start < after.length && before[start] === after[start]) {
    start++;
  }
  let end = 0;
  while (
    end < before.length - start &&
    end < after.length - start &&
    before[before.length - 1 - end] === after[after.length - 1 - end]
  ) {
    end++;
  }
  const split = (text: string): LinePiece[] =>
    [
      { text: text.slice(0, start), changed: false },
      { text: text.slice(start, text.length - end), changed: true },
      { text: text.slice(text.length - end), changed: false },
    ].filter((piece) => piece.text.length > 0);
  return [split(before), split(after)];
}

/**
 * Draws the lines of a hunk, pairing each run of deletions with the run of
 * additions after it so changed words can be highlighted.
 */
export function drawHunk(hunk: Hunk, highlight: boolean): DrawnLine[] {
  const lines = hunk.lines ?? [];
  const drawn: DrawnLine[] = lines.map((line, index) => ({
    index,
    line,
    pieces: [{ text: line.content, changed: false }],
  }));
  if (!highlight) {
    return drawn;
  }
  let index = 0;
  while (index < lines.length) {
    if (lines[index].kind !== 'deletion') {
      index++;
      continue;
    }
    const deletionStart = index;
    while (index < lines.length && lines[index].kind === 'deletion') index++;
    const additionStart = index;
    while (index < lines.length && lines[index].kind === 'addition') index++;
    const pairs = Math.min(additionStart - deletionStart, index - additionStart);
    for (let pair = 0; pair < pairs; pair++) {
      const [before, after] = changedPieces(
        lines[deletionStart + pair].content,
        lines[additionStart + pair].content,
      );
      drawn[deletionStart + pair].pieces = before;
      drawn[additionStart + pair].pieces = after;
    }
  }
  return drawn;
}

/** Arranges drawn lines into side by side rows. */
export function splitRows(lines: DrawnLine[]): SplitRow[] {
  const rows: SplitRow[] = [];
  let index = 0;
  while (index < lines.length) {
    const current = lines[index];
    if (current.line.kind === 'context') {
      rows.push({ left: current, right: current });
      index++;
      continue;
    }
    const deletions: DrawnLine[] = [];
    const additions: DrawnLine[] = [];
    while (index < lines.length && lines[index].line.kind === 'deletion')
      deletions.push(lines[index++]);
    while (index < lines.length && lines[index].line.kind === 'addition')
      additions.push(lines[index++]);
    for (let row = 0; row < Math.max(deletions.length, additions.length); row++) {
      rows.push({ left: deletions[row], right: additions[row] });
    }
  }
  return rows;
}

/** The header of a hunk without the ranges: the function name git found. */
export function hunkContext(header: string): string {
  const closing = header.indexOf('@@', 2);
  return closing < 0 ? '' : header.slice(closing + 2).trim();
}
