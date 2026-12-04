// Read Playwright case declarations without running a browser.
const ts = require('../e2e/node_modules/typescript');
const fs = require('node:fs');
const file = 'e2e/tests.spec.ts';
const source = ts.createSourceFile(file, fs.readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
const cases = [];
function visit(node) {
  if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === 'test') {
    const title = node.arguments[0];
    if (!title || !ts.isStringLiteral(title)) throw new Error('test title must be a literal');
    const id = title.text.match(/^(A\d{3}|S\d{3}) /)?.[1];
    if (!id) throw new Error('case ID missing: ' + title.text);
    let nested = node.parent;
    while (nested && !ts.isSourceFile(nested)) {
      if (ts.isIterationStatement(nested, false) || ts.isFunctionLike(nested)) throw new Error('grouped browser test: ' + id);
      nested = nested.parent;
    }
    const line = source.getLineAndCharacterOfPosition(node.getStart()).line + 1;
    cases.push({id, name: title.text, source: file, line});
  }
  ts.forEachChild(node, visit);
}
visit(source);
process.stdout.write(JSON.stringify(cases));
