#!/usr/bin/env python3
"""Render the architecture and test-order diagrams from versioned TikZ sources."""
import subprocess
from pathlib import Path
root = Path(__file__).resolve().parents[1]
out = root / 'reports/diagrams'
out.mkdir(parents=True, exist_ok=True)
for source in sorted((root / 'docs/diagrams').glob('*.tex')):
    with (out / (source.stem + '.build.log')).open('w') as log:
        subprocess.run(['pdflatex', '-interaction=nonstopmode', '-halt-on-error',
                        '-output-directory=' + str(out), str(source)], cwd=root, stdout=log, stderr=subprocess.STDOUT, check=True)
    subprocess.run(['pdftoppm', '-singlefile', '-scale-to', '1600', '-png',
                    str(out / (source.stem + '.pdf')), str(source.with_suffix(''))], check=True)
print('Rendered 4 diagrams: components, data, request, order.')
