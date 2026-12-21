/** A commit as the graph needs it. */
export interface GraphCommit {
  hash: string;
  parents: string[] | null;
}

/** A line of a graph row, between two lanes, from its top to its bottom. */
export interface GraphEdge {
  /** Lane at the top of the row, or the commit's lane for a line from the dot. */
  from: number;
  /** Lane at the bottom of the row, or the commit's lane for a line to the dot. */
  to: number;
  /** "through" crosses the row; "in" ends at the dot; "out" leaves the dot. */
  kind: 'through' | 'in' | 'out';
  /** Lane whose color the line takes. */
  color: number;
}

/** One row of the graph: where the commit's dot sits and the lines around it. */
export interface GraphRow {
  lane: number;
  edges: GraphEdge[];
  /** Number of lanes the row needs, for its width. */
  width: number;
}

/**
 * Lays out commits, children before parents, into lanes: each lane follows
 * a line of history and waits for the next commit it leads to.
 */
export function layOutGraph(commits: GraphCommit[]): GraphRow[] {
  // The commit each lane waits for; undefined marks a free lane.
  let lanes: (string | undefined)[] = [];
  const rows: GraphRow[] = [];

  for (const commit of commits) {
    let lane = lanes.indexOf(commit.hash);
    // A branch tip has no child above it: its lane starts at its dot.
    const tip = lane < 0;
    if (tip) {
      lane = firstFree(lanes);
    }
    const before = lanes.slice();

    // Lanes waiting for this commit end at its dot.
    const after = before.map((waited) => (waited === commit.hash ? undefined : waited));
    while (after.length <= lane) {
      after.push(undefined);
    }
    const parents = commit.parents ?? [];
    const [firstParent, ...otherParents] = parents;
    if (firstParent !== undefined) {
      // History keeps to the leftmost lane that waits for it.
      const existing = after.indexOf(firstParent);
      if (existing < 0 || existing > lane) {
        if (existing >= 0) {
          after[existing] = undefined;
        }
        after[lane] = firstParent;
      }
    }
    for (const parent of otherParents) {
      if (!after.includes(parent)) {
        after[firstFree(after)] = parent;
      }
    }

    const edges: GraphEdge[] = [];
    before.forEach((waited, index) => {
      if (waited === undefined) {
        return;
      }
      if (waited === commit.hash) {
        edges.push({ from: index, to: lane, kind: 'in', color: index });
      } else {
        edges.push({
          from: index,
          to: after.indexOf(waited),
          kind: 'through',
          color: index,
        });
      }
    });
    for (const parent of parents) {
      const target = after.indexOf(parent);
      edges.push({
        from: lane,
        to: target,
        kind: 'out',
        color: target === lane ? lane : target,
      });
    }

    lanes = trimFree(after);
    rows.push({
      lane,
      edges,
      width: Math.max(before.length, trimFree(after).length, lane + 1),
    });
  }
  return rows;
}

function firstFree(lanes: (string | undefined)[]): number {
  const free = lanes.indexOf(undefined);
  return free < 0 ? lanes.length : free;
}

function trimFree(lanes: (string | undefined)[]): (string | undefined)[] {
  let end = lanes.length;
  while (end > 0 && lanes[end - 1] === undefined) {
    end--;
  }
  return lanes.slice(0, end);
}
