import { describe, it, expect } from 'vitest';
import {
  isRootNoteCategory,
  getCategoryDisplayName,
  resolveProjectCategory,
  calculateNebulaAllocations,
  DEFAULT_MAX_NEBULAS
} from '../src/lib/nebulas';

describe('Nebula Labels & Category Allocation', () => {
  describe('isRootNoteCategory', () => {
    it('identifies root directories inside notes/ correctly', () => {
      expect(isRootNoteCategory('notes/architecture')).toBe(true);
      expect(isRootNoteCategory('notes/career')).toBe(true);
      expect(isRootNoteCategory('notes/data')).toBe(true);
      expect(isRootNoteCategory('notes/ai')).toBe(true);
      expect(isRootNoteCategory('notes/people')).toBe(true);
      expect(isRootNoteCategory('/notes/engineering/')).toBe(true);
    });

    it('rejects subdirectories deeper than 1 level in notes/', () => {
      expect(isRootNoteCategory('notes/ai/agents')).toBe(false);
      expect(isRootNoteCategory('notes/career/evaluations')).toBe(false);
      expect(isRootNoteCategory('notes/people/candidates/interviews')).toBe(false);
    });

    it('rejects directories outside notes/', () => {
      expect(isRootNoteCategory('sources/plans')).toBe(false);
      expect(isRootNoteCategory('sources/specs')).toBe(false);
      expect(isRootNoteCategory('daily')).toBe(false);
      expect(isRootNoteCategory('notes')).toBe(false);
      expect(isRootNoteCategory('')).toBe(false);
    });
  });

  describe('getCategoryDisplayName', () => {
    it('returns the directory name in uppercase', () => {
      expect(getCategoryDisplayName('notes/architecture')).toBe('ARCHITECTURE');
      expect(getCategoryDisplayName('notes/ai/agents')).toBe('AGENTS');
      expect(getCategoryDisplayName('sources/plans')).toBe('PLANS');
      expect(getCategoryDisplayName('daily')).toBe('DAILY');
    });
  });

  describe('resolveProjectCategory', () => {
    it('collapses deeply nested GitLab repository files into repository root', () => {
      const res = resolveProjectCategory('sources/gitlab/acme/edge/gateway/docs/superpowers/specs/2026-03-09.md');
      expect(res.category).toBe('sources/gitlab/acme/edge/gateway');
      expect(res.displayName).toBe('GATEWAY');
      expect(res.isProject).toBe(true);
    });

    it('collapses conductor tracks inside GitLab repository into repository root', () => {
      const res = resolveProjectCategory('sources/gitlab/acme/edge/gateway/conductor/tracks/recup/spec.md');
      expect(res.category).toBe('sources/gitlab/acme/edge/gateway');
      expect(res.displayName).toBe('GATEWAY');
      expect(res.isProject).toBe(true);
    });

    it('collapses GitHub repository documentation into repository root', () => {
      const res = resolveProjectCategory('sources/github/acme/data-pipeline/docs/index.md');
      expect(res.category).toBe('sources/github/acme/data-pipeline');
      expect(res.displayName).toBe('DATA-PIPELINE');
      expect(res.isProject).toBe(true);
    });

    it('preserves non-repository directories and subdirectories', () => {
      const res1 = resolveProjectCategory('notes/ai/agents/langgraph.md');
      expect(res1.category).toBe('notes/ai/agents');
      expect(res1.displayName).toBe('AGENTS');
      expect(res1.isProject).toBe(false);

      const res2 = resolveProjectCategory('daily/2026-09-09.md');
      expect(res2.category).toBe('daily');
      expect(res2.displayName).toBe('DAILY');
      expect(res2.isProject).toBe(false);
    });
  });

  describe('calculateNebulaAllocations', () => {
    const categories = [
      'notes/people',
      'notes/tools',
      'notes/career',
      'notes/processes',
      'notes/organization',
      'notes/ai',
      'notes/architecture',
      'notes/go',
      'notes/data',
      'notes/engineering',
      'notes/systems',
      'notes/infra',
      'notes/languages',
      'notes/observability',
      'notes/security',
      'notes/product',
      // Subdirectories
      'notes/ai/agents',
      'notes/career/evaluations',
      'notes/people/candidates',
      // External sources
      'sources/plans',
      'sources/specs',
    ];

    const catCounts: Record<string, number> = {
      'notes/people': 267,
      'notes/tools': 54,
      'notes/career': 52,
      'notes/processes': 38,
      'notes/organization': 35,
      'notes/ai': 31,
      'notes/architecture': 30,
      'notes/go': 28,
      'notes/data': 23,
      'notes/engineering': 22,
      'notes/systems': 19,
      'notes/infra': 16,
      'notes/languages': 13,
      'notes/observability': 10,
      'notes/security': 7,
      'notes/product': 1,
      // Subdirectories
      'notes/ai/agents': 13,
      'notes/career/evaluations': 10,
      'notes/people/candidates': 3,
      // External
      'sources/plans': 25,
      'sources/specs': 15,
    };

    it('allocates all mandatory root categories (>=2 notes) and project nebulas up to maxNebulas', () => {
      const result = calculateNebulaAllocations(categories, catCounts, DEFAULT_MAX_NEBULAS);

      expect(DEFAULT_MAX_NEBULAS).toBe(6);
      expect(result.rootCount).toBe(16);

      // Mandatory root note categories (count >= 2) must all be visible
      const mandatoryRoots = [
        'notes/people',
        'notes/tools',
        'notes/career',
        'notes/processes',
        'notes/organization',
        'notes/ai',
        'notes/architecture',
        'notes/go',
        'notes/data',
        'notes/engineering',
        'notes/systems',
        'notes/infra',
        'notes/languages',
        'notes/observability',
        'notes/security',
      ];

      mandatoryRoots.forEach(cat => {
        expect(result.overviewVisibleCategories.has(cat)).toBe(true);
        expect(result.categoryMap.get(cat)?.isOverviewVisible).toBe(true);
        expect(result.categoryMap.get(cat)?.isMandatoryRoot).toBe(true);
        expect(result.categoryMap.get(cat)?.dynSize).toBe(18);
      });

      // notes/product has 1 note, but as a level-1 notes/ category it is strategic and mandatory
      expect(result.overviewVisibleCategories.has('notes/product')).toBe(true);
      expect(result.categoryMap.get('notes/product')?.isMandatoryRoot).toBe(true);

      // Top project / other categories up to maxNebulas (6) are also visible
      expect(result.overviewVisibleCategories.has('sources/plans')).toBe(true); // 25 notes
      expect(result.overviewVisibleCategories.has('sources/specs')).toBe(true); // 15 notes
      expect(result.overviewVisibleCategories.has('notes/ai/agents')).toBe(true); // 13 notes
    });

    it('allocates all mandatory root categories plus custom number of project nebulas', () => {
      const result = calculateNebulaAllocations(categories, catCounts, 2);

      // Mandatory root categories are always preserved
      expect(result.overviewVisibleCategories.has('notes/architecture')).toBe(true);
      expect(result.overviewVisibleCategories.has('notes/people')).toBe(true);
      expect(result.overviewVisibleCategories.has('notes/career')).toBe(true);
      expect(result.overviewVisibleCategories.has('notes/product')).toBe(true);

      // Only top 2 non-root categories are visible
      expect(result.overviewVisibleCategories.has('sources/plans')).toBe(true); // top 1
      expect(result.overviewVisibleCategories.has('sources/specs')).toBe(true); // top 2
      expect(result.overviewVisibleCategories.has('notes/ai/agents')).toBe(false); // top 3 rejected
    });

    it('groups Git repositories by sector and caps overviewVisibleSectors to maxNebulas', () => {
      const projectCats = [
        'sources/gitlab/saas/frontend',
        'sources/gitlab/saas/backend',
        'sources/gitlab/apis/customer-api',
        'sources/gitlab/apis/order-api',
        'sources/gitlab/tools/cli',
        'sources/gitlab/infra/terraform',
        'sources/gitlab/mobile/app',
        'sources/gitlab/ai/inference',
      ];
      const projectCounts: Record<string, number> = {
        'sources/gitlab/saas/frontend': 50,
        'sources/gitlab/saas/backend': 60, // saas total: 110
        'sources/gitlab/apis/customer-api': 40,
        'sources/gitlab/apis/order-api': 35, // apis total: 75
        'sources/gitlab/infra/terraform': 30, // infra total: 30
        'sources/gitlab/mobile/app': 20, // mobile total: 20
        'sources/gitlab/ai/inference': 15, // ai total: 15
        'sources/gitlab/tools/cli': 5, // tools total: 5
      };

      // With maxNebulas = 3, only top 3 sectors (saas, apis, infra) are overview visible
      const result = calculateNebulaAllocations(projectCats, projectCounts, 3);
      expect(result.sectorMap.size).toBe(6);
      expect(result.overviewVisibleSectors.size).toBe(3);

      expect(result.sectorMap.get('saas')?.isOverviewVisible).toBe(true);
      expect(result.sectorMap.get('saas')?.priorityRank).toBe(1);
      expect(result.sectorMap.get('saas')?.totalNotes).toBe(110);

      expect(result.sectorMap.get('apis')?.isOverviewVisible).toBe(true);
      expect(result.sectorMap.get('apis')?.priorityRank).toBe(2);
      expect(result.sectorMap.get('apis')?.totalNotes).toBe(75);

      expect(result.sectorMap.get('infra')?.isOverviewVisible).toBe(true);
      expect(result.sectorMap.get('infra')?.priorityRank).toBe(3);
      expect(result.sectorMap.get('infra')?.totalNotes).toBe(30);

      // Remaining sectors exceed maxNebulas and are not overview visible
      expect(result.sectorMap.get('mobile')?.isOverviewVisible).toBe(false);
      expect(result.sectorMap.get('mobile')?.priorityRank).toBe(4);

      expect(result.sectorMap.get('ai')?.isOverviewVisible).toBe(false);
      expect(result.sectorMap.get('ai')?.priorityRank).toBe(5);

      expect(result.sectorMap.get('tools')?.isOverviewVisible).toBe(false);
      expect(result.sectorMap.get('tools')?.priorityRank).toBe(6);
    });
  });
});
