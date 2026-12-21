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
    };

/**
 * Splits a file as git left it into plain runs and conflict blocks, reading
 * the <<<<<<<, ||||||| (diff3), ======= and >>>>>>> markers.
 */
export function parseConflicts(content: string): ConflictBlock[] {
  const blocks: ConflictBlock[] = [];
  let text: string[] = [];
  let conflict: Extract<ConflictBlock, { kind: 'conflict' }> | undefined;
  let side: 'ours' | 'base' | 'theirs' = 'ours';
  for (const line of content.split('\n')) {
    if (!conflict && line.startsWith('<<<<<<< ')) {
      if (text.length) blocks.push({ kind: 'text', lines: text });
      text = [];
      conflict = {
        kind: 'conflict',
        ours: [],
        base: undefined,
        theirs: [],
        oursLabel: line.slice(8),
        theirsLabel: '',
      };
      side = 'ours';
    } else if (conflict && line.startsWith('||||||| ')) {
      conflict.base = [];
      side = 'base';
    } else if (conflict && line === '=======') {
      side = 'theirs';
    } else if (conflict && line.startsWith('>>>>>>> ')) {
      conflict.theirsLabel = line.slice(8);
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
    text.push('<<<<<<< ' + conflict.oursLabel, ...conflict.ours, '=======', ...conflict.theirs);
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
      lines.push('<<<<<<< ' + block.oursLabel, ...block.ours);
      if (block.base) lines.push('||||||| base', ...block.base);
      lines.push('=======', ...block.theirs, '>>>>>>> ' + block.theirsLabel);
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
