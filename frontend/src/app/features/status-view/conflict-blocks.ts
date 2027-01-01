/** A piece of a conflicted file: plain text, or a conflict between sides. */
export type ConflictBlock =
  | { kind: 'text'; lines: string[] }
  | {
      kind: 'conflict';
      ours: string[];
      base: string[] | undefined;
      theirs: string[];
      oursLabel: string;
      theirsLabel: string;
      /** What ends the marker lines before the newline: "\r" in a CRLF file. */
      lineEnd: '' | '\r';
    };

/**
 * Splits a file as git left it into plain runs and conflict blocks, reading
 * the <<<<<<<, ||||||| (diff3), ======= and >>>>>>> markers. Lines keep the
 * carriage return of a CRLF file, so it is written back as it was.
 */
export function parseConflicts(content: string): ConflictBlock[] {
  const blocks: ConflictBlock[] = [];
  let text: string[] = [];
  let conflict: Extract<ConflictBlock, { kind: 'conflict' }> | undefined;
  let side: 'ours' | 'base' | 'theirs' = 'ours';
  // The lines of the block being read, in case it is never closed.
  let raw: string[] = [];
  for (const line of content.split('\n')) {
    const marker = line.endsWith('\r') ? line.slice(0, -1) : line;
    raw.push(line);
    if (!conflict && marker.startsWith('<<<<<<< ')) {
      if (text.length) blocks.push({ kind: 'text', lines: text });
      text = [];
      conflict = {
        kind: 'conflict',
        ours: [],
        base: undefined,
        theirs: [],
        oursLabel: marker.slice(8),
        theirsLabel: '',
        lineEnd: marker === line ? '' : '\r',
      };
      raw = [line];
      side = 'ours';
    } else if (conflict && side === 'ours' && marker.startsWith('||||||| ')) {
      conflict.base = [];
      side = 'base';
    } else if (conflict && side !== 'theirs' && marker === '=======') {
      side = 'theirs';
    } else if (conflict && side === 'theirs' && marker.startsWith('>>>>>>> ')) {
      conflict.theirsLabel = marker.slice(8);
      blocks.push(conflict);
      conflict = undefined;
    } else if (conflict) {
      if (side === 'base') conflict.base!.push(line);
      else conflict[side].push(line);
    } else {
      text.push(line);
    }
  }
  if (conflict) {
    // An unclosed block is kept as text, so nothing is lost.
    text.push(...raw);
  }
  if (text.length) blocks.push({ kind: 'text', lines: text });
  return blocks;
}

/** Writes blocks back as file content, conflicts with their markers. */
export function writeBlocks(blocks: ConflictBlock[]): string {
  const lines: string[] = [];
  for (const block of blocks) {
    if (block.kind === 'text') {
      lines.push(...block.lines);
    } else {
      const end = block.lineEnd;
      lines.push('<<<<<<< ' + block.oursLabel + end, ...block.ours);
      if (block.base) lines.push('||||||| base' + end, ...block.base);
      lines.push('=======' + end, ...block.theirs, '>>>>>>> ' + block.theirsLabel + end);
    }
  }
  return lines.join('\n');
}

/** Replaces one conflict block with the chosen side or both. */
export function resolveBlock(
  blocks: ConflictBlock[],
  index: number,
  choice: 'ours' | 'theirs' | 'both' | 'bothTheirsFirst',
): ConflictBlock[] {
  return blocks.map((block, position) => {
    if (position !== index || block.kind !== 'conflict') return block;
    const lines =
      choice === 'ours'
        ? block.ours
        : choice === 'theirs'
          ? block.theirs
          : choice === 'both'
            ? [...block.ours, ...block.theirs]
            : [...block.theirs, ...block.ours];
    return { kind: 'text', lines };
  });
}
