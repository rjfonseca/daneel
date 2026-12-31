import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import React from 'react';

const { renderMermaidSvg } = vi.hoisted(() => ({
  renderMermaidSvg: vi.fn<(source: string) => Promise<string>>(),
}));

vi.mock('../src/lib/mermaidRenderer', () => ({
  renderMermaidSvg,
}));

import { MermaidDiagram, extractMermaidCode } from '../src/components/MermaidDiagram';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe('extractMermaidCode', () => {
  it('extracts code without trailing newline for language-mermaid blocks', () => {
    expect(
      extractMermaidCode(<code className="language-mermaid">{'graph TD\n  A --> B\n'}</code>),
    ).toBe('graph TD\n  A --> B');

    expect(
      extractMermaidCode(<code className="LANGUAGE-MERMAID">{'sequenceDiagram\n  A->>B: ping\n'}</code>),
    ).toBe('sequenceDiagram\n  A->>B: ping');
  });

  it('returns null for non-mermaid code elements or non-element children', () => {
    expect(extractMermaidCode(<code className="language-ts">{'const x = 1;\n'}</code>)).toBeNull();
    expect(extractMermaidCode(<code>{'plain code'}</code>)).toBeNull();
    expect(extractMermaidCode('plain text')).toBeNull();
    expect(extractMermaidCode(null)).toBeNull();
  });
});

describe('MermaidDiagram', () => {
  beforeEach(() => {
    renderMermaidSvg.mockReset();
  });

  it('shows loading state initially and renders SVG once resolved', async () => {
    const pending = deferred<string>();
    renderMermaidSvg.mockReturnValueOnce(pending.promise);

    render(<MermaidDiagram chart="graph TD\n  A[Client] --> B[Service]" />);

    expect(screen.getByTestId('mermaid-loading')).toHaveTextContent('Rendering Mermaid diagram...');
    expect(screen.queryByTestId('mermaid-diagram')).toBeNull();

    pending.resolve('<svg data-testid="mock-svg"><text>Client to Service</text></svg>');

    const diagram = await screen.findByTestId('mermaid-diagram');
    expect(diagram).toHaveAttribute('aria-label', 'Mermaid diagram');
    expect(screen.getByTestId('mock-svg')).toBeInTheDocument();
    expect(screen.queryByTestId('mermaid-loading')).toBeNull();
  });

  it('shows accessible error fallback and preserves source when rendering fails', async () => {
    renderMermaidSvg.mockRejectedValueOnce(new Error('Syntax error in diagram'));
    const badSource = 'graph TD\n  A -->';

    render(<MermaidDiagram chart={badSource} />);

    const alert = await screen.findByTestId('mermaid-error');
    expect(alert).toHaveAttribute('role', 'alert');
    expect(alert).toHaveTextContent('Unable to render Mermaid diagram');
    expect(alert).toHaveTextContent('Syntax error in diagram');
    expect(alert.querySelector('pre code')?.textContent).toBe(badSource);
    expect(screen.queryByTestId('mermaid-diagram')).toBeNull();
  });

  it('ignores stale render results when chart prop changes before previous render settles', async () => {
    const first = deferred<string>();
    const second = deferred<string>();
    renderMermaidSvg.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);

    const { rerender } = render(<MermaidDiagram chart="graph TD\n  A --> B" />);
    rerender(<MermaidDiagram chart="graph TD\n  C --> D" />);

    second.resolve('<svg data-testid="second-svg"><text>Second</text></svg>');
    await screen.findByTestId('second-svg');

    first.resolve('<svg data-testid="first-svg"><text>First</text></svg>');
    await waitFor(() => {
      expect(screen.queryByTestId('first-svg')).toBeNull();
      expect(screen.getByTestId('second-svg')).toBeInTheDocument();
    });
  });

  it('ignores render resolution after unmount', async () => {
    const pending = deferred<string>();
    renderMermaidSvg.mockReturnValueOnce(pending.promise);

    const { unmount } = render(<MermaidDiagram chart="graph TD\n  A --> B" />);
    unmount();

    pending.resolve('<svg data-testid="late-svg"></svg>');
    await Promise.resolve();
    expect(screen.queryByTestId('late-svg')).toBeNull();
  });

  it('renders plain pre/code without calling renderer for empty or whitespace-only input', () => {
    const { container } = render(<MermaidDiagram chart={'   \n  '} />);

    expect(renderMermaidSvg).not.toHaveBeenCalled();
    expect(container.querySelector('pre code')?.textContent).toBe('   \n  ');
    expect(screen.queryByTestId('mermaid-loading')).toBeNull();
  });
});
