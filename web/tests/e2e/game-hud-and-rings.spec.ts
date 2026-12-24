import { test, expect } from '@playwright/test';
import * as path from 'path';
import { fileURLToPath } from 'url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

test.describe('Game-Style HUD, ARMS Rings and Constellation Isolation', () => {
  const artifactDir = process.env.ARTIFACT_DIR || path.join(__dirname, '../../test-results');

  test('renders minimal cosmic HUD and toggles cosmic photons and ARMS rings', async ({ page }) => {
    test.setTimeout(90000);
    const errors: string[] = [];
    page.on('console', (msg) => {
      const full = `${msg.text()} at ${msg.location().url}`;
      if (msg.type() === 'error' && !full.includes('favicon.ico')) {
        errors.push(`Console Error: ${full}`);
      }
    });

    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    // 1. Verify cosmic command bar and stats
    await expect(page.getByText('PRIME RADIANT')).toBeVisible();
    await expect(page.getByTestId('cosmic-stat-notes')).toHaveText('58');
    await expect(page.getByTestId('cosmic-stat-links')).toHaveText('104');
    await expect(page.getByTestId('cosmic-stat-harvesters')).toHaveText('5');

    // Capture clean initial overview screenshot (galaxy + HUD)
    await page.screenshot({ 
      path: path.join(artifactDir, 'hud_game_galaxy_overview.png') 
    });

    // Toggle photons and orbital rings in the unified View panel.
    const viewBtn = page.locator('[data-testid="toggle-controls-btn"]');
    await expect(viewBtn).toBeVisible();
    await viewBtn.click();
    await page.waitForTimeout(300);

    const cosmicBtn = page.locator('[data-testid="toggle-cloak-photons"]');
    await expect(cosmicBtn).toBeVisible();
    await expect(cosmicBtn).toHaveAttribute('aria-pressed', 'true');

    // Disable cosmic photons
    await cosmicBtn.click();
    await page.waitForTimeout(600);
    await expect(cosmicBtn).toHaveAttribute('aria-pressed', 'false');

    // Re-enable cosmic photons
    await cosmicBtn.click();
    await page.waitForTimeout(600);
    await expect(cosmicBtn).toHaveAttribute('aria-pressed', 'true');

    // Capture screenshot with cosmic mode active
    await page.screenshot({ 
      path: path.join(artifactDir, 'hud_cosmic_mode_active.png') 
    });

    // 3. Verify ARMS rings toggle (off and back on)
    const ringsBtn = page.locator('[data-testid="toggle-cloak-perimeter"]');
    await expect(ringsBtn).toBeVisible();
    await expect(ringsBtn).toHaveAttribute('aria-pressed', 'true');

    // Disable ARMS rings (hides rings and stations)
    await ringsBtn.click();
    await page.waitForTimeout(600);
    await expect(ringsBtn).toHaveAttribute('aria-pressed', 'false');
    await page.screenshot({ 
      path: path.join(artifactDir, 'hud_arms_toggled_off.png') 
    });

    // Re-enable ARMS rings
    await ringsBtn.click();
    await page.waitForTimeout(600);
    await expect(ringsBtn).toHaveAttribute('aria-pressed', 'true');

    // Close the View panel.
    await viewBtn.click();
    await page.waitForTimeout(300);

    // 4. Open controls menu on demand
    const controlsBtn = page.locator('[data-testid="toggle-controls-btn"]');
    await controlsBtn.click();
    await page.waitForTimeout(500);

    const controlsPopover = page.locator('[data-testid="controls-popover"]');
    await expect(controlsPopover).toBeVisible();
    await expect(page.locator('[data-testid="max-nebulas-value"]')).toHaveText('6');
    await expect(page.locator('[data-testid="edge-mode-auto"]')).toBeVisible();

    // Close controls menu
    await controlsBtn.click();
    await expect(controlsPopover).not.toBeVisible();

    expect(errors).toEqual([]);
  });

  test('searches a note, isolates its constellation, and renders FloatingNoteCard HUD', async ({ page }) => {
    test.setTimeout(60000);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    // 1. Open search via HUD Quick Search (Cmd+K)
    const searchBtn = page.locator('[data-testid="quick-search-btn"]');
    await searchBtn.click();
    await page.waitForTimeout(500);

    // Type search query
    const searchInput = page.locator('input[placeholder*="Search notes"]');
    await expect(searchInput).toBeVisible();
    await searchInput.fill('architecture example 0');
    await page.waitForTimeout(1000);

    // Select a note result (ignore NEBULA category items)
    const noteOption = page.getByRole('option').filter({ hasText: 'notes/architecture/note-0.md' });
    await expect(noteOption).toBeVisible({ timeout: 5000 });
    await noteOption.click();
    await page.waitForTimeout(1500);

    // 2. Verify FloatingNoteCard is visible
    const floatingHud = page.locator('[data-testid="floating-note-hud"]');
    await expect(floatingHud).toBeVisible();

    // 3. Verify Isolated Constellation badge is active
    const constellationBadge = page.locator('[data-testid="constellation-hud-badge"]');
    await expect(constellationBadge).toBeVisible();
    await expect(constellationBadge).toHaveText(/Isolated Constellation/);

    // Capture screenshot of isolated constellation with floating HUD
    await page.screenshot({ 
      path: path.join(artifactDir, 'hud_constellation_isolation_active.png') 
    });

    // 4. Maximize and restore the HUD
    const maxBtn = page.locator('[data-testid="toggle-maximize-note"]');
    await maxBtn.click();
    await page.waitForTimeout(500);
    await maxBtn.click();
    await page.waitForTimeout(500);

    // 5. Restore full galaxy via badge
    await constellationBadge.click();
    await page.waitForTimeout(800);
    await expect(constellationBadge).not.toBeVisible();

    // Close HUD
    const closeBtn = page.locator('[data-testid="close-note-drawer"]');
    await closeBtn.click();
    await expect(floatingHud).not.toBeVisible();
  });

  test('inspects an ARMS orbital satellite with holographic telemetry', async ({ page }) => {
    test.setTimeout(60000);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.goto('/');
    await page.waitForSelector('[data-testid="cosmic-loading-overlay"]', { state: 'detached', timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1000);

    // Open search to locate a Harvester orbital station
    const searchBtn = page.locator('[data-testid="quick-search-btn"]');
    await searchBtn.click();
    await page.waitForTimeout(500);

    const searchInput = page.locator('input[placeholder*="Search notes"]');
    await searchInput.fill('harvester');
    await page.waitForTimeout(1000);

    const harvesterOption = page.locator('[role="option"]').filter({ hasText: 'Harvester' }).first();
    await expect(harvesterOption).toBeVisible({ timeout: 5000 });
    await harvesterOption.click();
    await page.waitForTimeout(1500);

    // Verify ARMS inspector card opened
    const inspectorCard = page.locator('[data-testid="arms-inspector-card"]');
    await expect(inspectorCard).toBeVisible();
    await expect(inspectorCard.getByText('online', { exact: true })).toBeVisible();
    const headerBounds = await page.getByTestId('command-bridge').boundingBox();
    const inspectorBounds = await inspectorCard.boundingBox();
    expect(headerBounds).not.toBeNull();
    expect(inspectorBounds).not.toBeNull();
    expect(Math.abs(inspectorBounds!.y - headerBounds!.y - headerBounds!.height - 8)).toBeLessThanOrEqual(1);
    await page.screenshot({ 
      path: path.join(artifactDir, 'hud_arms_station_inspector.png') 
    });
    await page.locator('[data-testid="close-arms-inspector"]').click();
    await expect(inspectorCard).not.toBeVisible();
  });
});
