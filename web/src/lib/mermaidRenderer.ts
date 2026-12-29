type MermaidModule = typeof import('mermaid').default;

let mermaidPromise: Promise<MermaidModule> | null = null;
let renderCounter = 0;
let renderQueue: Promise<void> = Promise.resolve();

function loadMermaid(): Promise<MermaidModule> {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid')
      .then((mod) => {
        const mermaid = mod.default;
        mermaid.initialize({
          startOnLoad: false,
          theme: 'dark',
          securityLevel: 'strict',
          fontFamily: 'inherit',
          suppressErrorRendering: true,
        });
        return mermaid;
      })
      .catch((error) => {
        mermaidPromise = null;
        throw error;
      });
  }
  return mermaidPromise;
}

function cleanupMermaidNodes(id: string): void {
  if (typeof document === 'undefined') return;
  document.getElementById(id)?.remove();
  document.getElementById(`d${id}`)?.remove();
}

export function renderMermaidSvg(source: string): Promise<string> {
  const id = `daneel-mermaid-${++renderCounter}`;
  const run = async (): Promise<string> => {
    const mermaid = await loadMermaid();
    try {
      const result = await mermaid.render(id, source);
      return result.svg;
    } finally {
      cleanupMermaidNodes(id);
    }
  };

  const task = renderQueue.then(run, run);
  renderQueue = task.then(
    () => undefined,
    () => undefined,
  );
  return task;
}
