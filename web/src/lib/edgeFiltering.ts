/**
 * Progressive Disclosure (LOD) and Edge Filtering Mechanics
 *
 * In dense knowledge graphs, tens of thousands of overlapping edges create an
 * unreadable "white blob". This module applies zoom- and context-driven Level of
 * Detail (LOD):
 *
 * 1. Overview (Distant camera):
 *    - Hides intra-cluster edges.
 *    - Shows only faint filaments between super-hubs or major bridges.
 * 2. Intermediate (Medium zoom):
 *    - Reveals edges for the focused sector or at reduced opacity.
 * 3. Deep Zoom:
 *    - Reveals the full topology with crisp clarity.
 * 4. Focus / Hover:
 *    - Highlights the interacting node's connected filaments.
 */

export type EdgeVisibilityMode = 'auto' | 'bridges' | 'focus' | 'all';

export interface EdgeFilterContext {
  cameraRatio: number;
  mode: EdgeVisibilityMode;
  hoveredNodeId?: string | null;
  selectedNodeId?: string | null;
  focusedCategory?: string | null;
}

export interface EdgeData {
  source?: string;
  target?: string;
  isCrossCluster?: boolean;
  sourceCategory?: string;
  targetCategory?: string;
  sourceDegree?: number;
  targetDegree?: number;
  originalHidden?: boolean;
  size?: number;
  color?: string;
  hidden?: boolean;
  [key: string]: unknown;
}

export interface ReducedEdgeAttributes {
  hidden: boolean;
  color: string;
  size: number;
  zIndex: number;
}

/**
 * Computes visual edge attributes based on the current visualization context.
 */
export function computeEdgeDisplay(
  data: EdgeData,
  source: string,
  target: string,
  ctx: EdgeFilterContext
): ReducedEdgeAttributes {
  // Centripetal force edges (invisible ForceAtlas2 anchors) are never rendered
  if (data.originalHidden === true || source.startsWith('__CAT_') || target.startsWith('__CAT_')) {
    return {
      hidden: true,
      color: 'rgba(0,0,0,0)',
      size: 0.1,
      zIndex: 0,
    };
  }

  const isConnectedToHover = Boolean(
    ctx.hoveredNodeId && (source === ctx.hoveredNodeId || target === ctx.hoveredNodeId)
  );
  const isConnectedToSelect = Boolean(
    ctx.selectedNodeId && (source === ctx.selectedNodeId || target === ctx.selectedNodeId)
  );

  // 1. Hover / Selection Highlight (ultra-thin stellar filaments)
  if (isConnectedToHover || isConnectedToSelect) {
    return {
      hidden: false,
      color: 'rgba(186, 230, 253, 0.40)', // Ultra-thin cyan/white stellar filaments
      size: 0.25,
      zIndex: 10,
    };
  }

  const isCross = Boolean(data.isCrossCluster);
  const ratio = typeof ctx.cameraRatio === 'number' && !Number.isNaN(ctx.cameraRatio) ? ctx.cameraRatio : 1.0;
  const sDeg = Number(data.sourceDegree) || 0;
  const tDeg = Number(data.targetDegree) || 0;
  const isMajorBridge = isCross && (sDeg >= 10 || tDeg >= 10);

  // 2. Mode: Inter-Cluster Bridges Only
  if (ctx.mode === 'bridges') {
    if (isCross) {
      return {
        hidden: false,
        color: 'rgba(99, 102, 241, 0.04)',
        size: 0.12,
        zIndex: 2,
      };
    }
    return {
      hidden: true,
      color: 'rgba(0,0,0,0)',
      size: 0.1,
      zIndex: 0,
    };
  }

  // 3. Mode: Strict Focus on Active Sector
  if (ctx.mode === 'focus') {
    if (ctx.focusedCategory) {
      const cleanFocused = ctx.focusedCategory.replace('__SECTOR_', '').replace('__CAT_', '').toLowerCase();
      const srcCat = (data.sourceCategory || '').toLowerCase();
      const tgtCat = (data.targetCategory || '').toLowerCase();
      const srcSec = typeof data.sourceSectorKey === 'string' ? data.sourceSectorKey.toLowerCase() : '';
      const tgtSec = typeof data.targetSectorKey === 'string' ? data.targetSectorKey.toLowerCase() : '';
      const srcMatches = srcCat === cleanFocused || srcCat.startsWith(cleanFocused + '/') || srcSec === cleanFocused;
      const tgtMatches = tgtCat === cleanFocused || tgtCat.startsWith(cleanFocused + '/') || tgtSec === cleanFocused;
      const inSector = srcMatches || tgtMatches;

      if (inSector) {
        const isInternal = srcMatches && tgtMatches;
        return {
          hidden: false,
          color: isInternal ? 'rgba(147, 197, 253, 0.16)' : 'rgba(99, 102, 241, 0.06)',
          size: isInternal ? 0.18 : 0.10,
          zIndex: isInternal ? 3 : 1,
        };
      }
    }
    return {
      hidden: true,
      color: 'rgba(0,0,0,0)',
      size: 0.1,
      zIndex: 0,
    };
  }

  // 4. Mode: All Edges
  if (ctx.mode === 'all') {
    return {
      hidden: false,
      color: isCross ? 'rgba(99, 102, 241, 0.03)' : 'rgba(148, 163, 184, 0.025)',
      size: 0.10,
      zIndex: 1,
    };
  }

  // 5. Mode 'auto' (Zoom-driven Progressive Disclosure / LOD)
  // Overview / Panoramic Cosmic View (ratio >= 0.65)
  if (ratio >= 0.65) {
    // Show only major filaments between active super-hubs in overview
    if (isMajorBridge) {
      return {
        hidden: false,
        color: 'rgba(99, 102, 241, 0.025)',
        size: 0.10,
        zIndex: 1,
      };
    }
    // Hide all other edges in overview to prevent the white blob
    return {
      hidden: true,
      color: 'rgba(0,0,0,0)',
      size: 0.1,
      zIndex: 0,
    };
  }

  // Intermediate Zoom (0.35 <= ratio < 0.65)
  if (ratio >= 0.35) {
    if (ctx.focusedCategory) {
      const inFocused =
        data.sourceCategory === ctx.focusedCategory && data.targetCategory === ctx.focusedCategory;
      if (inFocused) {
        return {
          hidden: false,
          color: 'rgba(147, 197, 253, 0.12)',
          size: 0.18,
          zIndex: 2,
        };
      }
    }

    if (isCross) {
      return {
        hidden: false,
        color: 'rgba(99, 102, 241, 0.04)',
        size: 0.12,
        zIndex: 1,
      };
    }

    return {
      hidden: false,
      color: 'rgba(148, 163, 184, 0.02)',
      size: 0.10,
      zIndex: 0,
    };
  }

  // Deep Zoom (ratio < 0.35)
  return {
    hidden: false,
    color: isCross ? 'rgba(99, 102, 241, 0.10)' : 'rgba(148, 163, 184, 0.06)',
    size: isCross ? 0.16 : 0.12,
    zIndex: 1,
  };
}

/**
 * Creates the edgeReducer function to pass to Sigma options.
 */
export function createEdgeReducer(
  arg1: ((edge: string) => { source: string; target: string } | undefined) | (() => EdgeFilterContext),
  arg2?: () => EdgeFilterContext
) {
  let getEndpoints: ((edge: string) => { source: string; target: string } | undefined) | undefined;
  let getContext: () => EdgeFilterContext;

  if (typeof arg2 === 'function') {
    getEndpoints = arg1 as (edge: string) => { source: string; target: string } | undefined;
    getContext = arg2;
  } else {
    getContext = arg1 as () => EdgeFilterContext;
  }

  return (edge: string, data: Record<string, unknown>) => {
    let source = (data.source as string) || '';
    let target = (data.target as string) || '';

    if ((!source || !target) && getEndpoints) {
      const ep = getEndpoints(edge);
      if (ep) {
        source = ep.source;
        target = ep.target;
      }
    }

    if (!source || !target) return data;

    const ctx = getContext();
    const result = computeEdgeDisplay(data as EdgeData, source, target, ctx);

    return {
      ...data,
      ...result,
    };
  };
}
