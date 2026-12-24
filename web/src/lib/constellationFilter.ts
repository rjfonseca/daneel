/**
 * @file constellationFilter.ts
 * Computes constellation isolation (k-hop neighborhood).
 * When focusing a central note, isolates the stellar neighborhood within 1–2 hops
 * while dimming background galaxy noise.
 */

import type Graph from 'graphology';

export interface ConstellationResult {
  centerNodeId: string;
  visibleNodes: Set<string>;
  visibleEdges: Set<string>;
  hopDistances: Map<string, number>;
  isNodeInConstellation: (nodeId: string) => boolean;
  isEdgeInConstellation: (edgeId: string) => boolean;
  getNodeDimmingAlpha: (nodeId: string) => number;
}

/**
 * Computes the constellation around a target star up to `maxHops` hops.
 * Nodes outside the constellation receive near-zero opacity for cosmic fade-out.
 */
export function computeConstellation(
  graph: Graph,
  targetNodeId: string | null | undefined,
  maxHops: number = 2
): ConstellationResult | null {
  if (!targetNodeId || !graph.hasNode(targetNodeId)) {
    return null;
  }

  const visibleNodes = new Set<string>();
  const visibleEdges = new Set<string>();
  const hopDistances = new Map<string, number>();

  // BFS to collect nodes up to maxHops
  const queue: Array<{ id: string; hop: number }> = [{ id: targetNodeId, hop: 0 }];
  visibleNodes.add(targetNodeId);
  hopDistances.set(targetNodeId, 0);

  while (queue.length > 0) {
    const current = queue.shift()!;
    if (current.hop >= maxHops) {
      continue;
    }

    graph.forEachNeighbor(current.id, (neighbor: string) => {
      // Skip synthetic nebula anchor nodes (__CAT_) for conceptual constellations
      if (neighbor.startsWith('__CAT_')) return;

      if (!visibleNodes.has(neighbor)) {
        visibleNodes.add(neighbor);
        hopDistances.set(neighbor, current.hop + 1);
        queue.push({ id: neighbor, hop: current.hop + 1 });
      }
    });
  }

  // Collect edges connecting nodes inside the constellation
  visibleNodes.forEach((nodeId) => {
    graph.forEachEdge(nodeId, (edge: string, _attributes: Record<string, unknown>, source: string, target: string) => {
      if (visibleNodes.has(source) && visibleNodes.has(target)) {
        visibleEdges.add(edge);
      }
    });
  });

  return {
    centerNodeId: targetNodeId,
    visibleNodes,
    visibleEdges,
    hopDistances,
    isNodeInConstellation: (nodeId: string) => visibleNodes.has(nodeId),
    isEdgeInConstellation: (edgeId: string) => visibleEdges.has(edgeId),
    getNodeDimmingAlpha: (nodeId: string) => {
      if (nodeId === targetNodeId) return 1.0;
      const hop = hopDistances.get(nodeId);
      if (hop === 1) return 0.95;
      if (hop === 2) return 0.70;
      return 0.03; // Deep fade-out for nodes outside the constellation
    },
  };
}
