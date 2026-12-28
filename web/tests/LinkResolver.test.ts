import { describe, it, expect } from 'vitest';
import {
  preprocessWikiLinks,
  normalizeRelativePath,
  resolveInternalLink
} from '../src/lib/linkResolver';

describe('LinkResolver', () => {
  describe('preprocessWikiLinks', () => {
    it('converts standard Obsidian wikilinks to custom markdown links', () => {
      const input = 'As seen in [[Hexagonal Architecture]] and [[Domain Events]].';
      const output = preprocessWikiLinks(input);
      expect(output).toBe('As seen in [Hexagonal Architecture](wikilink:Hexagonal%20Architecture) and [Domain Events](wikilink:Domain%20Events).');
    });

    it('converts wikilinks with alias to markdown links with display text', () => {
      const input = 'See [[notes/ai/agents|Autonomous Agents]] for details.';
      const output = preprocessWikiLinks(input);
      expect(output).toBe('See [Autonomous Agents](wikilink:notes%2Fai%2Fagents) for details.');
    });

    it('handles empty or null strings gracefully', () => {
      expect(preprocessWikiLinks('')).toBe('');
      expect(preprocessWikiLinks(null)).toBe('');
    });
  });

  describe('normalizeRelativePath', () => {
    it('normalizes parent traversal properly', () => {
      expect(normalizeRelativePath('notes/architecture', '../../sources/meetings/2026.md'))
        .toBe('sources/meetings/2026.md');
      expect(normalizeRelativePath('notes/ai/agents', '../prompts.md'))
        .toBe('notes/ai/prompts.md');
      expect(normalizeRelativePath('notes', './career/senior.md'))
        .toBe('notes/career/senior.md');
    });
  });

  describe('resolveInternalLink', () => {
    const mockNodes = [
      { id: 'notes/architecture/render-rules-vs-presenter.md', title: 'Render Rules vs Presenter' },
      { id: 'sources/meetings/2026-09-08-frontend-guild.md', title: 'Frontend Guild' },
      { id: 'notes/ai/agents.md', title: 'Autonomous Agents' },
      { id: 'notes/career/plan-2026.md', title: 'Plan 2026' }
    ];

    it('ignores external URLs', () => {
      expect(resolveInternalLink('https://google.com')).toBeNull();
      expect(resolveInternalLink('http://example.com')).toBeNull();
      expect(resolveInternalLink('mailto:test@example.com')).toBeNull();
    });

    it('resolves exact match by node ID', () => {
      const resolved = resolveInternalLink('notes/ai/agents.md', undefined, mockNodes);
      expect(resolved).toBe('notes/ai/agents.md');
    });

    it('resolves relative markdown link', () => {
      const currentNote = 'notes/architecture/render-rules-vs-presenter.md';
      const href = '../../sources/meetings/2026-09-08-frontend-guild.md';
      const resolved = resolveInternalLink(href, currentNote, mockNodes);
      expect(resolved).toBe('sources/meetings/2026-09-08-frontend-guild.md');
    });

    it('resolves wikilink by title or basename', () => {
      const wikilink = 'wikilink:Autonomous%20Agents';
      const resolved = resolveInternalLink(wikilink, undefined, mockNodes);
      expect(resolved).toBe('notes/ai/agents.md');
    });

    it('resolves wikilink by direct filename without .md', () => {
      const wikilink = 'wikilink:plan-2026';
      const resolved = resolveInternalLink(wikilink, undefined, mockNodes);
      expect(resolved).toBe('notes/career/plan-2026.md');
    });
  });
});
