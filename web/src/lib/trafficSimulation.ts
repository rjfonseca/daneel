/**
 * @file trafficSimulation.ts
 * Adaptive cosmic traffic simulation ("data photons / starships")
 * traveling along visible edges inside the galaxy viewport.
 *
 * Adaptive Principles:
 * 1. Constant screen-space feel: transit motion stays lively regardless of zoom altitude.
 * 2. Viewport-Aware: photons spawn dynamically on edges currently visible in the user's
 *    viewport, avoiding dead zones.
 * 3. Ephemeral eye-candy: upon reaching the target star, a photon dissolves into the core
 *    while new photons spawn continuously to keep the galaxy alive.
 */

import type Graph from 'graphology';

export interface SpaceShip {
  id: number;
  source: string;
  target: string;
  progress: number; // 0.0 to 1.0
  speed: number;    // normalized speed per second (1 / durationSec)
  color: string;
  size: number;
  durationSec: number; // Strictly controlled transit duration (zoom-independent)
  hops?: number;       // Consecutive hops inside dense clusters
  screenDistPx?: number;
  currentDistPx?: number;
  speedPxPerSec?: number;
  reverse?: boolean;
}

export class TrafficSimulator {
  private ships: SpaceShip[] = [];
  private graph: Graph | null = null;
  private nextId = 1;
  private candidateEdges: Array<{ source: string; target: string }> = [];
  private targetPoolSize = 10;

  private photonColors = [
    'rgba(56, 189, 248, 0.95)',  // Stellar Cyan / Blue
    'rgba(168, 85, 247, 0.95)', // Plasma Violet
    'rgba(52, 211, 153, 0.95)',  // Quantum Emerald
    'rgba(251, 191, 36, 0.95)',  // Solar Gold
    'rgba(244, 114, 182, 0.95)', // Stellar Pink
  ];

  constructor(graph?: Graph, shipCount: number = 10) {
    this.targetPoolSize = shipCount;
    if (graph) {
      this.init(graph, shipCount);
    }
  }

  public init(graph: Graph, shipCount: number = 10): void {
    this.graph = graph;
    this.ships = [];
    this.targetPoolSize = shipCount;
    this.candidateEdges = [];

    graph.forEachEdge((_edge, _attrs, source, target) => {
      // Skip synthetic nebula category nodes
      if (!source.startsWith('__CAT_') && !target.startsWith('__CAT_')) {
        this.candidateEdges.push({ source, target });
      }
    });

    if (this.candidateEdges.length === 0) return;

    // Initialize with smooth transit durations
    for (let i = 0; i < shipCount; i++) {
      const edge = this.candidateEdges[Math.floor(Math.random() * this.candidateEdges.length)];
      const reverse = Math.random() > 0.5;
      const durationSec = 3.2 + Math.random() * 2.4;
      this.ships.push({
        id: this.nextId++,
        source: reverse ? edge.target : edge.source,
        target: reverse ? edge.source : edge.target,
        progress: Math.random(),
        speed: 1 / durationSec,
        durationSec,
        hops: 0,
        color: this.photonColors[i % this.photonColors.length],
        size: 1.8 + Math.random() * 0.8,
        speedPxPerSec: 100,
        screenDistPx: 200,
        currentDistPx: Math.random() * 200,
      });
    }
  }

  /**
   * Advances simulation with a constant travel time per edge.
   * Regardless of camera zoom, photons smoothly traverse each edge and
   * may occasionally hop once to a neighboring node in dense clusters.
   */
  public update(
    deltaTimeSec: number,
    getNodeViewportPos?: (nodeId: string) => { x: number; y: number } | null,
    viewportWidth: number = typeof window !== 'undefined' ? window.innerWidth : 1280,
    viewportHeight: number = typeof window !== 'undefined' ? window.innerHeight : 800,
    isNodeVisible?: (nodeId: string) => boolean
  ): void {
    if (!this.graph || this.candidateEdges.length === 0) return;

    const margin = 80;
    const minX = -margin;
    const maxX = viewportWidth + margin;
    const minY = -margin;
    const maxY = viewportHeight + margin;

    // 1. Update and filter active photons
    const survivingShips: SpaceShip[] = [];

    for (let i = 0; i < this.ships.length; i++) {
      const ship = this.ships[i];

      // Discard photon if either endpoint is hidden by constellation or sector filtering
      if (isNodeVisible && (!isNodeVisible(ship.source) || !isNodeVisible(ship.target))) {
        continue;
      }
      if (this.graph && this.graph.hasEdge(ship.source, ship.target)) {
        if (this.graph.getEdgeAttribute(ship.source, ship.target, 'hidden') === true) {
          continue;
        }
      }

      if (getNodeViewportPos) {
        const p1 = getNodeViewportPos(ship.source);
        const p2 = getNodeViewportPos(ship.target);

        // Skip if either node vanished or both are completely outside the viewport
        if (!p1 || !p2) continue;
        const p1Off = p1.x < minX || p1.x > maxX || p1.y < minY || p1.y > maxY;
        const p2Off = p2.x < minX || p2.x > maxX || p2.y < minY || p2.y > maxY;
        if (p1Off && p2Off) continue;

        const screenDist = Math.hypot(p2.x - p1.x, p2.y - p1.y);
        ship.screenDistPx = Math.max(10, screenDist);

        // Velocity based on smooth constant transit duration (3.0s - 5.5s)
        const duration = ship.durationSec || 3.5;
        ship.progress += deltaTimeSec / duration;

        // Reached destination node
        if (ship.progress >= 1.0) {
          const currentHops = ship.hops || 0;
          // Subtle continuous hop in dense clusters (at most 1 extra hop, 25% chance)
          if (currentHops < 1 && Math.random() < 0.25 && this.graph.hasNode(ship.target)) {
            const neighbors = this.graph.neighbors(ship.target).filter(
              n => !n.startsWith('__CAT_') && !n.startsWith('__SECTOR_') && n !== ship.source && (!isNodeVisible || isNodeVisible(n))
            );
            if (neighbors.length > 0) {
              const nextTarget = neighbors[Math.floor(Math.random() * neighbors.length)];
              ship.source = ship.target;
              ship.target = nextTarget;
              ship.progress = 0.0;
              ship.hops = currentHops + 1;
              ship.durationSec = 3.0 + Math.random() * 2.0; // 3.0s to 5.0s
              survivingShips.push(ship);
              continue;
            }
          }
          // Dissolve into the stellar core
          continue;
        }

        survivingShips.push(ship);
      } else {
        // Fallback when screen positions are unavailable (e.g. unit tests)
        const duration = ship.durationSec || 3.5;
        ship.progress += deltaTimeSec / duration;
        if (ship.progress < 1.0) {
          survivingShips.push(ship);
        }
      }
    }

    this.ships = survivingShips;

    // 2. Organically repopulate the photon pool (at most 1 new photon per frame)
    if (getNodeViewportPos && this.ships.length < this.targetPoolSize) {
      const needed = this.targetPoolSize - this.ships.length;
      let attempts = 0;
      let spawned = 0;

      while (spawned < needed && spawned < 1 && attempts < 16) {
        attempts++;
        const edge = this.candidateEdges[Math.floor(Math.random() * this.candidateEdges.length)];
        
        // Do not spawn photons on edges hidden by constellation or sector filters
        if (isNodeVisible && (!isNodeVisible(edge.source) || !isNodeVisible(edge.target))) {
          continue;
        }
        if (this.graph && this.graph.hasEdge(edge.source, edge.target)) {
          if (this.graph.getEdgeAttribute(edge.source, edge.target, 'hidden') === true) {
            continue;
          }
        }

        const p1 = getNodeViewportPos(edge.source);
        const p2 = getNodeViewportPos(edge.target);

        if (!p1 || !p2) continue;

        const p1In = p1.x >= minX && p1.x <= maxX && p1.y >= minY && p1.y <= maxY;
        const p2In = p2.x >= minX && p2.x <= maxX && p2.y >= minY && p2.y <= maxY;

        if (!p1In && !p2In) continue;

        const screenDist = Math.hypot(p2.x - p1.x, p2.y - p1.y);
        // Skip microscopic (< 8px) or overly long (> 1200px) edges
        if (screenDist < 8 || screenDist > 1200) continue;

        const reverse = Math.random() > 0.5;
        const durationSec = 3.2 + Math.random() * 2.2; // Smooth 3.2s to 5.4s crossing
        this.ships.push({
          id: this.nextId++,
          source: reverse ? edge.target : edge.source,
          target: reverse ? edge.source : edge.target,
          progress: 0,
          speed: 1 / durationSec,
          durationSec,
          hops: 0,
          color: this.photonColors[Math.floor(Math.random() * this.photonColors.length)],
          size: 1.8 + Math.random() * 0.8,
          screenDistPx: screenDist,
          currentDistPx: 0,
        });

        spawned++;
      }
    }
  }

  public getShips(): SpaceShip[] {
    return this.ships;
  }

  public render(
    ctx: CanvasRenderingContext2D,
    getNodeViewportPos: (nodeId: string) => { x: number; y: number } | null,
    isNodeVisible?: (nodeId: string) => boolean
  ): void {
    if (this.ships.length === 0) return;

    ctx.save();

    for (let i = 0; i < this.ships.length; i++) {
      const ship = this.ships[i];

      // Hide photons for nodes or edges outside the active constellation or sector
      if (isNodeVisible && (!isNodeVisible(ship.source) || !isNodeVisible(ship.target))) {
        continue;
      }
      if (this.graph && this.graph.hasEdge(ship.source, ship.target)) {
        if (this.graph.getEdgeAttribute(ship.source, ship.target, 'hidden') === true) {
          continue;
        }
      }

      const p1 = getNodeViewportPos(ship.source);
      const p2 = getNodeViewportPos(ship.target);
      if (!p1 || !p2) continue;

      const currentX = p1.x + (p2.x - p1.x) * ship.progress;
      const currentY = p1.y + (p2.y - p1.y) * ship.progress;

      // Luminous photon trail with adaptive pixel length (~24px)
      const dist = ship.screenDistPx || Math.hypot(p2.x - p1.x, p2.y - p1.y);
      const trailFraction = dist > 0 ? Math.min(0.25, 24 / dist) : 0.08;
      const tailProgress = Math.max(0, ship.progress - trailFraction);

      const tailX = p1.x + (p2.x - p1.x) * tailProgress;
      const tailY = p1.y + (p2.y - p1.y) * tailProgress;

      // Smooth fade-in / fade-out opacity at edge endpoints
      const alpha = Math.sin(ship.progress * Math.PI);

      // Beam trail stroke
      ctx.beginPath();
      ctx.moveTo(tailX, tailY);
      ctx.lineTo(currentX, currentY);
      ctx.strokeStyle = ship.color.replace('0.95', `${(alpha * 0.6).toFixed(2)}`);
      ctx.lineWidth = ship.size * 0.9;
      ctx.stroke();

      // Translucent halo without shadowBlur (60fps HiDPI friendly)
      ctx.beginPath();
      ctx.arc(currentX, currentY, ship.size * 2.4, 0, 2 * Math.PI);
      ctx.fillStyle = ship.color.replace('0.95', `${(alpha * 0.24).toFixed(2)}`);
      ctx.fill();

      // Bright head point (photon core)
      ctx.beginPath();
      ctx.arc(currentX, currentY, ship.size, 0, 2 * Math.PI);
      ctx.fillStyle = `rgba(255, 255, 255, ${(alpha * 0.95).toFixed(2)})`;
      ctx.fill();
    }

    ctx.restore();
  }
}
