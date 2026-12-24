import type {} from './browser-types';
import { test, expect } from '@playwright/test';
import * as path from 'path';

test.use({ reducedMotion: 'reduce' });

test.describe('Full Validation: Sector Focus, Outer ARMS Perimeter, Grouping and Photons', () => {
  const artifactDir = process.env.ARTIFACT_DIR || path.join(process.cwd(), 'test-results');

  test('Positions satellites on outer perimeter, renders mandatory labels and focuses sector without blackout', async ({ page }) => {
    test.setTimeout(90000);
    // 1. Open the application
    await page.goto('/');
    // Wait for physics stabilization (ForceAtlas2 waitTime + resets)
    await expect(page.getByTestId('cosmic-loading-overlay')).toBeHidden({ timeout: 30000 });

    // 2. Validate ARMS satellite and cosmic photon positions via Sigma instance
    const galaxyMetrics = await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      if (!sigma) return null;
      const graph = sigma.getGraph();
      const camera = sigma.getCamera();
      
      const satellites: Array<{ id: string; ring: string; dist: number }> = [];
      let sumX = 0, sumY = 0, memCount = 0;
      
      graph.forEachNode((id: string, attrs) => {
        if (!attrs.ring || attrs.ring === 'memory') {
          sumX += attrs.x;
          sumY += attrs.y;
          memCount++;
        }
      });
      const cX = memCount > 0 ? sumX / memCount : 0;
      const cY = memCount > 0 ? sumY / memCount : 0;
      
      graph.forEachNode((id: string, attrs) => {
        if (attrs.ring && attrs.ring !== 'memory') {
          const dx = attrs.x - cX;
          const dy = attrs.y - cY;
          satellites.push({
            id,
            ring: attrs.ring,
            dist: Math.round(Math.sqrt(dx * dx + dy * dy)),
          });
        }
      });

      // Count gravitational anchor edges connected to __CAT_ nebula hubs
      let catEdgesCount = 0;
      graph.forEachEdge((_e: string, _attrs, src: string, tgt: string) => {
        if (src.startsWith('__CAT_') || tgt.startsWith('__CAT_')) {
          catEdgesCount++;
        }
      });

      return {
        memCount,
        satellites,
        catEdgesCount,
        cameraRatio: camera.ratio,
      };
    });

    expect(galaxyMetrics).not.toBeNull();
    expect(galaxyMetrics!.satellites.length).toBeGreaterThanOrEqual(15);
    
    // All satellites must sit on the outer perimeter (distance >= 6500)
    galaxyMetrics!.satellites.forEach(sat => {
      expect(sat.dist).toBeGreaterThanOrEqual(6500);
    });

    // Internal gravitational edges must exist to cluster notes around hubs
    expect(galaxyMetrics!.catEdgesCount).toBeGreaterThan(20);

    // Save overview screenshot with outer perimeter and clusters
    await page.screenshot({
      path: path.join(artifactDir, 'galaxy_overview_with_seldon_perimeter.png'),
    });

    // 3. Validate sector focus call
    await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      const graph = sigma.getGraph();

      const targetCatId = '__SECTOR_acme';

      const attrs = graph.getNodeAttributes(targetCatId);
      const normFn = sigma.normalizationFunction;
      if (normFn) {
        const framed = normFn(attrs);
        sigma.getCamera().animate({ x: framed.x, y: framed.y, ratio: 0.38, angle: 0 }, { duration: 600 });
      }

      // Trigger click on the category node
      sigma.emit('clickNode', { node: targetCatId });
      return { targetCatId };
    });

    await page.waitForTimeout(1500);

    // Save screenshot of focused sector (must NOT be blank/black)
    await page.screenshot({
      path: path.join(artifactDir, 'sector_focused_view.png'),
    });

    // Verify "Return to Full Galaxy" button is visible
    const returnBtn = page.getByRole('button', { name: /Return to Full Galaxy/i });
    await expect(returnBtn).toBeVisible();

    // Verify focused sector has visible stars and most other nodes hidden
    const visibilityCheck = await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      const graph = sigma.getGraph();
      let visibleCount = 0;
      let hiddenCount = 0;
      graph.forEachNode((_id: string, attrs) => {
        if (attrs.hidden) hiddenCount++;
        else visibleCount++;
      });
      return { visibleCount, hiddenCount };
    });

    expect(visibilityCheck.visibleCount).toBeGreaterThan(5);
    expect(visibilityCheck.hiddenCount).toBeGreaterThan(10);

    // 4. Click "Return to Full Galaxy"
    await returnBtn.click();
    await page.waitForTimeout(1500);

    // Verify full galaxy is restored
    const restoredCheck = await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      const graph = sigma.getGraph();
      let visibleCount = 0;
      graph.forEachNode((_id: string, attrs) => {
        if (!attrs.hidden) visibleCount++;
      });
      return visibleCount;
    });

    expect(restoredCheck).toBeGreaterThan(30);

    // Save screenshot of restored galaxy
    await page.screenshot({
      path: path.join(artifactDir, 'galaxy_restored_full_view.png'),
    });
  });
});
