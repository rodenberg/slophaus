import type { Reference } from '@backend/domain';

/** A folder of branches (names with /) or a branch. */
export interface BranchNode {
  key: string;
  label: string;
  depth: number;
  reference?: Reference;
  folder: boolean;
}

/**
 * Turns branch names into rows, with a folder row for each "/" level, in
 * name order. Collapsed folders hide their content.
 */
export function branchRows(
  references: Reference[],
  collapsed: Set<string>,
  stripPrefix = '',
): BranchNode[] {
  const sorted = [...references].sort((first, second) => first.name.localeCompare(second.name));
  const rows: BranchNode[] = [];
  const seenFolders = new Set<string>();
  for (const reference of sorted) {
    const name =
      stripPrefix && reference.name.startsWith(stripPrefix)
        ? reference.name.slice(stripPrefix.length)
        : reference.name;
    const parts = name.split('/');
    let path = '';
    let hidden = false;
    for (let depth = 0; depth < parts.length - 1; depth++) {
      path = path ? `${path}/${parts[depth]}` : parts[depth];
      const key = stripPrefix + path;
      if (!hidden && !seenFolders.has(key)) {
        seenFolders.add(key);
        rows.push({ key, label: parts[depth], depth, folder: true });
      }
      if (collapsed.has(key)) {
        hidden = true;
      }
    }
    if (!hidden) {
      rows.push({
        key: reference.fullName,
        label: parts[parts.length - 1],
        depth: parts.length - 1,
        reference,
        folder: false,
      });
    }
  }
  return rows;
}
