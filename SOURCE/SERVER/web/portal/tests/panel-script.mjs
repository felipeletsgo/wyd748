import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import ts from 'typescript';

const compiled = new Map();

/** Loads a program of the staff panel, with its local imports, in one simulated page. */
export function loadPanel(name, page, loaded = new Map()) {
  if (loaded.has(name)) return loaded.get(name);
  if (!compiled.has(name)) {
    const source = readFileSync(new URL(`../src/scripts/${name}.ts`, import.meta.url), 'utf8');
    compiled.set(name, new vm.Script(ts.transpileModule(source, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText, { filename: `${name}.ts` }));
  }
  const exports = {};
  loaded.set(name, exports);
  compiled.get(name).runInNewContext({ ...page, exports, require: path => page.modules?.[path] ?? loadPanel(path.slice(2), page, loaded) });
  return exports;
}
