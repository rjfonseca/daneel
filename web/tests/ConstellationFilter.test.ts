import { describe, it, expect } from 'vitest';
import Graph from 'graphology';
import { computeConstellation } from '../src/lib/constellationFilter';

describe('ConstellationFilter (k-Hop Isolation)', () => {
  it('returns null for a missing or null node', () => {
    const graph = new Graph();
    expect(computeConstellation(graph, null)).toBeNull();
    expect(computeConstellation(graph, 'nonexistent')).toBeNull();
  });

  it('isolates 1-hop and 2-hop constellations accurately', () => {
    const graph = new Graph();
    // Build graph: Target -> N1 -> N2 -> N3 (3 hops)
    graph.addNode('target', { title: 'Target' });
    graph.addNode('n1', { title: 'Neighbor 1' });
    graph.addNode('n2', { title: 'Neighbor 2' });
    graph.addNode('n3', { title: 'Distant 3' });
    graph.addNode('detached', { title: 'Disconnected' });

    graph.addEdge('target', 'n1');
    graph.addEdge('n1', 'n2');
    graph.addEdge('n2', 'n3');

    // With maxHops = 2: Target (hop 0), n1 (hop 1), n2 (hop 2)
    const result = computeConstellation(graph, 'target', 2);
    expect(result).not.toBeNull();
    if (!result) return;

    expect(result.visibleNodes.has('target')).toBe(true);
    expect(result.visibleNodes.has('n1')).toBe(true);
    expect(result.visibleNodes.has('n2')).toBe(true);
    expect(result.visibleNodes.has('n3')).toBe(false); // 3 hops is outside
    expect(result.visibleNodes.has('detached')).toBe(false);

    expect(result.hopDistances.get('target')).toBe(0);
    expect(result.hopDistances.get('n1')).toBe(1);
    expect(result.hopDistances.get('n2')).toBe(2);

    expect(result.getNodeDimmingAlpha('target')).toBe(1.0);
    expect(result.getNodeDimmingAlpha('n1')).toBe(0.95);
    expect(result.getNodeDimmingAlpha('n2')).toBe(0.70);
    expect(result.getNodeDimmingAlpha('n3')).toBe(0.03);
    expect(result.getNodeDimmingAlpha('detached')).toBe(0.03);
  });

  it('ignores synthetic __CAT_ anchor nodes during hop traversal', () => {
    const graph = new Graph();
    graph.addNode('target', { title: 'Target' });
    graph.addNode('__CAT_ai', { title: 'AI Nebula' });
    graph.addNode('peer', { title: 'Peer' });

    graph.addEdge('target', '__CAT_ai');
    graph.addEdge('target', 'peer');

    const result = computeConstellation(graph, 'target', 2);
    expect(result).not.toBeNull();
    if (!result) return;

    expect(result.visibleNodes.has('peer')).toBe(true);
    expect(result.visibleNodes.has('__CAT_ai')).toBe(false);
  });
});
