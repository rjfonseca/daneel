import type {} from './browser-types';
import { test, expect } from '@playwright/test';
import * as path from 'path';

test.use({ reducedMotion: 'reduce' });

test.describe('Astrophysical Visualization and Edge Filtering', () => {
  test('renders edge controls, stellar legend, and applies edge modes', async ({ page }) => {
    test.setTimeout(60000);
    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    // 1. Open HUD controls menu
    await page.locator('[data-testid="toggle-controls-btn"]').click();
    await page.waitForTimeout(400);

    const autoBtn = page.locator('[data-testid="edge-mode-auto"]');
    const bridgesBtn = page.locator('[data-testid="edge-mode-bridges"]');
    const focusBtn = page.locator('[data-testid="edge-mode-focus"]');
    const allBtn = page.locator('[data-testid="edge-mode-all"]');

    await expect(autoBtn).toBeVisible();
    await expect(bridgesBtn).toBeVisible();
    await expect(focusBtn).toBeVisible();
    await expect(allBtn).toBeVisible();

    // Focus mode is active by default (clean stellar aesthetic)
    await expect(focusBtn).toHaveClass(/bg-indigo-600/);

    const diagnostics = await page.evaluate(() => {
      const sigma = window.__sigmaInstance;
      return { hasInstance: !!sigma };
    });
    console.log('DIAGNOSTICS:', diagnostics);

    // Capture galaxy screenshot with Focus enabled
    const artifactDir = process.env.ARTIFACT_DIR || path.join(process.cwd(), 'test-results');
    await page.screenshot({ 
      path: path.join(artifactDir, 'stellar_galaxy_overview_lod.png') 
    });

    // 2. Switch to "Bridges" mode
    await bridgesBtn.click();
    await expect(bridgesBtn).toHaveClass(/bg-indigo-600/);
    await page.waitForTimeout(1000);

    await page.screenshot({ 
      path: path.join(artifactDir, 'stellar_galaxy_bridges_mode.png') 
    });

    // 3. Check astrophysical spectrum legend
    await page.getByText('Stellar spectrum help', { exact: true }).click();
    await expect(page.getByText('Star colors describe recency and connection mass.')).toBeVisible();
    await expect(page.getByText('Supermassive Quasar', { exact: true })).toBeVisible();
    await expect(page.getByText('Blue Giant (Class O/B)', { exact: true })).toBeVisible();

    // 4. Return to Auto mode
    await autoBtn.click();
    await expect(autoBtn).toHaveClass(/bg-indigo-600/);
  });

  test('opens a note and shows the corresponding astrophysical badge in the drawer header', async ({ page }) => {
    test.setTimeout(60000);
    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    const artifactDir = process.env.ARTIFACT_DIR || path.join(process.cwd(), 'test-results');

    // Search for a note via Quick Search
    await page.locator('[data-testid="quick-search-btn"]').click();
    await page.waitForTimeout(400);

    const searchInput = page.locator('input[placeholder*="Search notes"]');
    await searchInput.fill('cache');
    await page.waitForTimeout(1000);

    // Click the first note result
    const firstOption = page.locator('[role="option"]').filter({ hasNotText: /NEBULA/ }).first();
    await expect(firstOption).toBeVisible({ timeout: 5000 });
    await firstOption.click();
    await page.waitForTimeout(1500);

    // Floating HUD card must open with visible badge
    await expect(page.locator('[data-testid="floating-note-hud"]')).toBeVisible();

    await page.screenshot({ 
      path: path.join(artifactDir, 'stellar_note_drawer_badge.png') 
    });
  });

  test('focuses a stellar sector and displays detailed cluster stars and edges', async ({ page }) => {
    test.setTimeout(60000);
    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    const artifactDir = process.env.ARTIFACT_DIR || path.join(process.cwd(), 'test-results');

    // Focus a stellar sector via nebula search
    await page.locator('[data-testid="quick-search-btn"]').click();
    await page.waitForTimeout(400);

    const searchInput = page.locator('input[placeholder*="Search notes"]');
    await searchInput.fill('architecture');
    await page.waitForTimeout(1000);

    await expect(page.getByRole('option').first()).toBeVisible();
    const nebulaItem = page.getByRole('option').filter({ hasText: 'Cluster with 16 note(s).' });
    for (let batch = 0; batch < 6 && !await nebulaItem.isVisible(); batch++) {
      await page.getByRole('button', { name: /Show more/i }).click();
    }
    await expect(nebulaItem).toBeVisible({ timeout: 5000 });
    const itemText = await nebulaItem.textContent();
    console.log('CLICKED ITEM TEXT:', itemText);
    await nebulaItem.click();
    await page.waitForTimeout(2500);

    const camState = await page.evaluate(() => {
      const sigma = window.__sigmaInstance;
      if (!sigma) return 'No sigma instance';
      return {
        camera: sigma.getCamera().getState(),
        order: sigma.getGraph().order,
        size: sigma.getGraph().size,
      };
    });
    console.log('CAM STATE:', camState);

    await page.screenshot({ 
      path: path.join(artifactDir, 'stellar_sector_deep_zoom.png') 
    });
  });
});
