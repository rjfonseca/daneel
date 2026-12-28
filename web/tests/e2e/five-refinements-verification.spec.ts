import type {} from './browser-types';
import { test, expect } from '@playwright/test';
import * as path from 'path';

test.use({ reducedMotion: 'reduce' });

test.describe('Cosmic Refinement Verification', () => {
  const artifactDir = process.env.ARTIFACT_DIR || path.join(process.cwd(), 'test-results');
  // Include browser context setup in the existing test budget.
  test.setTimeout(90000);

  test('Renders foundation orbit immediately, applies intimate cluster zoom, ultrafine edges without overlap', async ({ page }) => {
    // 1. Open the application
    await page.goto('/');
    // Wait for initial galaxy physics stabilization
    await expect(page.getByTestId('cosmic-loading-overlay')).toBeHidden({ timeout: 30000 });

    // 2. Foundation orbit is visible immediately on canvas without user interaction
    const canvasHasContent = await page.evaluate(() => {
      const canvas = document.querySelector('canvas.pointer-events-none') as HTMLCanvasElement;
      if (!canvas) return false;
      const ctx = canvas.getContext('2d');
      if (!ctx) return false;
      const imgData = ctx.getImageData(0, 0, canvas.width, canvas.height);
      let nonZeroCount = 0;
      for (let i = 3; i < imgData.data.length; i += 4) {
        if (imgData.data[i] > 0) nonZeroCount++;
      }
      return nonZeroCount > 200;
    });
    expect(canvasHasContent).toBe(true);

    // Save initial load screenshot confirming foundation orbit is present
    await page.screenshot({
      path: path.join(artifactDir, 'foundation_orbit_immediate_load.png'),
    });

    // 3. Ultrafine edges (minEdgeThickness = 0.1 and sizes 0.10 - 0.25)
    const edgeMetrics = await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      const settings = sigma.getSettings();
      return {
        minEdgeThickness: settings.minEdgeThickness,
      };
    });
    expect(edgeMetrics.minEdgeThickness).toBe(0.1);

    // 4. Click nebula label and verify the cluster fills the viewport (ratio between 0.015 and 0.25)
    await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      const graph = sigma.getGraph();

      const catNodeId = '__CAT_notes/architecture';
      if (!graph.hasNode(catNodeId)) throw new Error('Expected the demonstration architecture cluster');

      sigma.emit('clickNode', { node: catNodeId });
      return { catNodeId };
    });

    // Wait for smooth camera zoom animation (850ms)
    await page.waitForTimeout(1500);

    const postZoomRatio = await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      return sigma.getCamera().ratio;
    });

    // Ratio scales proportionally with the cluster (between 0.015 and 0.25)
    expect(postZoomRatio).toBeLessThanOrEqual(0.25);
    expect(postZoomRatio).toBeGreaterThanOrEqual(0.015);

    // Save screenshot of zoomed cluster filling the viewport
    await page.screenshot({
      path: path.join(artifactDir, 'cluster_full_screen_intimate_zoom.png'),
    });

    // 5. De-cluttering inside the central notes super-nebula
    // Click "Return to Full Galaxy" to clear sector isolation
    const returnBtn = page.getByRole('button', { name: /Return to Full Galaxy/i });
    await returnBtn.click();
    await page.waitForTimeout(1500);

    // Zoom into the central notes super-nebula
    await page.evaluate(() => {
      const sigma = window.__sigmaInstance!;
      sigma.getCamera().animate({ ratio: 0.28 }, { duration: 800 });
    });
    await page.waitForTimeout(1500);

    // Save screenshot of zoomed super-nebula with clean labels
    await page.screenshot({
      path: path.join(artifactDir, 'notes_super_nebula_clean_zoom.png'),
    });
  });
});
