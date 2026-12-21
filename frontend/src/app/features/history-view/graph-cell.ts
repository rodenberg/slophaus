import { Component, computed, input } from '@angular/core';
import type { GraphRow } from '@shared/graph/commit-graph';

export const LANE_WIDTH = 14;
const DOT_RADIUS = 4;
const LANE_COLORS = 6;

/**
 * One row of the commit graph as SVG: lines between lanes and the commit's
 * dot. A filled dot is a commit, a ring a merge, a dashed ring the
 * uncommitted changes (section 7.6).
 */
@Component({
  selector: 'app-graph-cell',
  template: `
    <svg
      [attr.width]="width()"
      [attr.height]="height()"
      [attr.viewBox]="'0 0 ' + width() + ' ' + height()"
    >
      @for (path of paths(); track $index) {
        <path
          [attr.d]="path.d"
          [attr.stroke]="path.color"
          fill="none"
          stroke-width="2"
          stroke-linecap="round"
        />
      }
      @if (kind() === 'working') {
        <circle
          [attr.cx]="dotX()"
          [attr.cy]="height() / 2"
          [attr.r]="dotRadius"
          fill="var(--color-background)"
          [attr.stroke]="dotColor()"
          stroke-width="2"
          stroke-dasharray="2 2"
        />
      } @else if (kind() === 'merge') {
        <circle
          [attr.cx]="dotX()"
          [attr.cy]="height() / 2"
          [attr.r]="dotRadius"
          fill="var(--color-background)"
          [attr.stroke]="dotColor()"
          stroke-width="2"
        />
      } @else {
        <circle
          [attr.cx]="dotX()"
          [attr.cy]="height() / 2"
          [attr.r]="dotRadius"
          [attr.fill]="dotColor()"
        />
      }
    </svg>
  `,
  styles: `
    :host {
      display: block;
      flex: none;
    }
    svg {
      display: block;
      overflow: visible;
    }
  `,
})
export class GraphCell {
  readonly row = input.required<GraphRow>();
  readonly lanes = input(1);
  readonly height = input(26);
  readonly kind = input<'commit' | 'merge' | 'working'>('commit');
  protected readonly dotRadius = DOT_RADIUS;

  protected readonly width = computed(() => Math.max(1, this.lanes()) * LANE_WIDTH + 4);
  protected readonly dotX = computed(() => this.x(this.row().lane));
  protected readonly dotColor = computed(() => color(this.row().lane));

  protected readonly paths = computed(() => {
    const height = this.height();
    const middle = height / 2;
    const row = this.row();
    return row.edges
      .filter((edge) => edge.to >= 0 && edge.from >= 0)
      .map((edge) => {
        const fromX = this.x(edge.from);
        const toX = this.x(edge.to);
        let d: string;
        if (edge.kind === 'through') {
          d =
            fromX === toX
              ? `M${fromX},0 L${toX},${height}`
              : `M${fromX},0 C${fromX},${middle} ${toX},${middle} ${toX},${height}`;
        } else if (edge.kind === 'in') {
          d =
            fromX === toX
              ? `M${fromX},0 L${toX},${middle}`
              : `M${fromX},0 C${fromX},${middle * 0.8} ${toX},${middle * 0.4} ${toX},${middle}`;
        } else {
          d =
            fromX === toX
              ? `M${fromX},${middle} L${toX},${height}`
              : `M${fromX},${middle} C${toX},${middle} ${toX},${middle} ${toX},${height}`;
        }
        return { d, color: color(edge.color) };
      });
  });

  private x(lane: number): number {
    return lane * LANE_WIDTH + LANE_WIDTH / 2 + 2;
  }
}

function color(lane: number): string {
  return `var(--lane-${lane % LANE_COLORS})`;
}
