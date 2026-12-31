import React, { useEffect, useState } from 'react';
import { renderMermaidSvg } from '@/lib/mermaidRenderer';

interface MermaidDiagramProps {
  chart: string;
}

function collectText(node: React.ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') {
    return String(node);
  }
  if (Array.isArray(node)) {
    return node.map(collectText).join('');
  }
  if (React.isValidElement<{ children?: React.ReactNode }>(node)) {
    return collectText(node.props.children);
  }
  return '';
}

export function extractMermaidCode(children: React.ReactNode): string | null {
  const childArray = React.Children.toArray(children);
  if (childArray.length !== 1) return null;

  const onlyChild = childArray[0];
  if (!React.isValidElement<{ className?: string; children?: React.ReactNode }>(onlyChild)) {
    return null;
  }

  const className = onlyChild.props.className ?? '';
  if (!/\blanguage-mermaid\b/i.test(className)) {
    return null;
  }

  return collectText(onlyChild.props.children).replace(/\r?\n$/, '');
}

type RenderState =
  | { status: 'loading' }
  | { status: 'ready'; svg: string }
  | { status: 'error'; message: string };

export const MermaidDiagram = React.memo(function MermaidDiagram({ chart }: MermaidDiagramProps) {
  const isEmpty = chart.trim().length === 0;
  const [state, setState] = useState<RenderState>({ status: 'loading' });

  useEffect(() => {
    if (isEmpty) return;

    let cancelled = false;
    setState({ status: 'loading' });

    renderMermaidSvg(chart)
      .then((svg) => {
        if (!cancelled) {
          setState({ status: 'ready', svg });
        }
      })
      .catch((error: unknown) => {
        if (!cancelled) {
          const message = error instanceof Error ? error.message : 'Invalid Mermaid syntax';
          setState({ status: 'error', message });
        }
      });

    return () => {
      cancelled = true;
    };
  }, [chart, isEmpty]);

  if (isEmpty) {
    return (
      <pre>
        <code>{chart}</code>
      </pre>
    );
  }

  if (state.status === 'loading') {
    return (
      <div
        data-testid="mermaid-loading"
        role="status"
        className="not-prose my-4 rounded-lg border border-indigo-500/20 bg-[#0b0d17]/70 px-4 py-3 font-mono text-xs text-indigo-300/80"
      >
        Rendering Mermaid diagram...
      </div>
    );
  }

  if (state.status === 'error') {
    return (
      <div
        data-testid="mermaid-error"
        role="alert"
        className="not-prose my-4 rounded-lg border border-rose-500/30 bg-rose-950/20 p-3 text-xs text-rose-200"
      >
        <div className="font-semibold">Unable to render Mermaid diagram</div>
        <div className="mt-1 font-mono text-[11px] text-rose-300/90">{state.message}</div>
        <pre className="mt-2 overflow-x-auto rounded bg-black/40 p-2 font-mono text-xs text-gray-300">
          <code>{chart}</code>
        </pre>
      </div>
    );
  }

  return (
    <figure
      data-testid="mermaid-diagram"
      aria-label="Mermaid diagram"
      className="not-prose my-4 overflow-x-auto rounded-lg border border-indigo-500/20 bg-[#0b0d17]/80 p-4 [&_svg]:mx-auto [&_svg]:h-auto [&_svg]:max-w-full"
      dangerouslySetInnerHTML={{ __html: state.svg }}
    />
  );
});
