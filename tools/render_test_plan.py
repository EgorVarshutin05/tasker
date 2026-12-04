#!/usr/bin/env python3
"""Convert the repository test plan to a printable LaTeX source."""
import re
import json
from pathlib import Path

root = Path(__file__).resolve().parents[1]
source = (root / 'docs/test-plan.md').read_text()


def escape(text):
    text = re.sub(r'\[([^\]]+)\]\(#[^)]+\)', r'\1', text)
    text = text.replace('`', '').replace('**', '')
    mapping = {'\\': r'\textbackslash{}', '&': r'\&', '%': r'\%', '$': r'\$',
               ',': r',\allowbreak{}', '#': r'\#', '_': r'\_\allowbreak{}', '/': r'/\allowbreak{}', '=': r'=\allowbreak{}', '@': r'@\allowbreak{}', '{': r'\{', '}': r'\}', '~': r'\textasciitilde{}',
               '^': r'\textasciicircum{}', '→': r'$\to$', '×': r'$\times$', '≤': r'$\leq$'}
    escaped = ''.join(mapping.get(c, c) for c in text)
    escaped = re.sub(r'\b[0-9a-f]{32,64}\b', lambda m: r'\allowbreak{}'.join(m[0][n:n+12] for n in range(0,len(m[0]),12)), escaped)
    return re.sub(r'([a-z0-9])([A-Z])', lambda m: m[1] + r'\allowbreak{}' + m[2], escaped)


out = [r'''\documentclass[12pt,a4paper]{extarticle}
\usepackage{cmap}
\usepackage[T2A]{fontenc}
\usepackage[utf8]{inputenc}
\usepackage[english,russian]{babel}
\usepackage[left=30mm,right=15mm,top=20mm,bottom=20mm]{geometry}
\usepackage{setspace,indentfirst,longtable,array,graphicx,needspace}
\usepackage[hidelinks,unicode]{hyperref}
\onehalfspacing
\setlength{\parindent}{1.25cm}
\setlength{\tabcolsep}{3pt}
\renewcommand{\arraystretch}{1.2}
\setlength{\emergencystretch}{5em}
\AtBeginDocument{\shorthandoff{"}}
\begin{document}
\hypersetup{pageanchor=false}
\begin{titlepage}\centering
ПетрГУ\\Курс «Верификация ПО»\vfill
{\Large План тестирования приложения «Задачи»}\par
\vspace{1cm}Личные задачи и совместные проекты\par
\vfill Редакция от 4 декабря 2026 года\par
\end{titlepage}
\hypersetup{pageanchor=true}
\tableofcontents\clearpage
''']
result_path = root / 'docs/test-results.json'
if result_path.exists():
    execution = json.loads(result_path.read_text())
    cover = r'\vspace{1cm}Ответственный за тестирование\\' + escape(execution['tester']) + r'\par'
    out[0] = out[0].replace(r'\vfill Редакция', cover + '\n' + r'\vfill Редакция')
lines = source.splitlines()
i = 0
card_open = False
while i < len(lines):
    line = lines[i]
    if line.startswith('<!--'):
        i += 1
        continue
    if line.startswith('# '):
        i += 1
        continue
    if line.startswith('!['):
        match = re.fullmatch(r'!\[(.*?)\]\(diagrams/([a-z]+)\.png\)', line)
        if not match:
            raise ValueError('unsupported diagram: ' + line)
        out.append(r'\begin{center}\includegraphics[width=\linewidth,height=.68\textheight,keepaspectratio]{reports/diagrams/' + match[2] + r'.pdf}\par\small ' + escape(match[1]) + r'\end{center}')
        i += 1
        continue
    if line.startswith('|'):
        table = []
        while i < len(lines) and lines[i].startswith('|'):
            cells = [c.strip() for c in lines[i].strip().strip('|').split('|')]
            if not all(re.fullmatch(r'[:\- ]+', c) for c in cells):
                table.append(cells)
            i += 1
        n = len(table[0])
        widths = {2: [0.48, 0.46], 3: [0.14, 0.63, 0.17],
                  5: [0.14, 0.14, 0.17, 0.30, 0.17], 7: [0.10, 0.11, 0.10, 0.19, 0.19, 0.12, 0.09]}.get(n, [0.9/n]*n)
        if n == 5 and table[0][0] == 'Дата':
            widths = [0.15, 0.18, 0.27, 0.24, 0.12]
        if n == 7 and table[0][0] == 'Номер отчёта ID':
            widths = [0.08, 0.13, 0.10, 0.18, 0.20, 0.14, 0.13]
        if n == 4 and table[0] == ['ID', 'Требование', 'Критерий приёмки', 'Аттестация']:
            widths = [0.10, 0.34, 0.38, 0.14]
        if n == 3 and table[0][0] == 'Элемент':
            widths = [0.18, 0.35, 0.41]
        cols = '|' + '|'.join(r'>{\raggedright\arraybackslash}p{' + str(w) + r'\dimexpr\linewidth-' + str(2*n*3) + r'pt\relax}' for w in widths) + '|'
        out.append((r'\begingroup\footnotesize' if n >= 5 else r'\begingroup\small') + r'\setstretch{1.1}\begin{longtable}{' + cols + r'}\hline')
        header = ' & '.join(escape(c) for c in table[0]) + r' \\ \hline'
        out.extend([header, r'\endfirsthead', header, r'\endhead'])
        for row in table[1:]:
            out.append(' & '.join(escape(c) if c else r'\rule{0pt}{1.4em}' for c in row) + r' \\ \hline')
        out.append(r'\end{longtable}\endgroup')
        continue
    if line.startswith(('## ', '### ', '#### ')) and card_open:
        out.append(r'\end{minipage}\par\addvspace{10pt}')
        card_open = False
    if line.startswith('#### '):
        out.append(r'\par\addvspace{8pt}\noindent\begin{minipage}{\linewidth}\setstretch{1.12}\setlength{\parindent}{0pt}\setlength{\parskip}{3pt}\textbf{' + escape(line[5:]) + r'}\par\smallskip')
        card_open = True
    elif line.startswith('## '):
        title = re.sub(r'^\d+\.\s*', '', line[3:])
        out.append(r'\clearpage\section{' + escape(title) + '}')
    elif line.startswith('### '):
        title = line[4:]
        if re.match(r'^\d+\.\d+ ', title):
            out.append(r'\subsection{' + escape(re.sub(r'^\d+\.\d+ ', '', title)) + '}')
        else:
            out.append(r'\subsection*{' + escape(title) + '}')
    elif line.strip():
        out.append(escape(line) + '\n')
    i += 1
if card_open:
    out.append(r'\end{minipage}')
out.append(r'\end{document}')
(root / 'docs/task_test_plan.tex').write_text('\n'.join(out) + '\n')
