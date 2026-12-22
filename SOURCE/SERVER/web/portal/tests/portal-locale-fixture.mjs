import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import ts from 'typescript';

function compile(name) {
  return ts.transpileModule(readFileSync(new URL(`../src/lib/${name}.ts`, import.meta.url), 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText;
}

const localeScript = compile('portal-locale');
const phrases = { exports: {} };
vm.runInNewContext(compile('portal-pt'), phrases);

export function runLocalizedModule(compiled, context) {
  const locale = { exports: {}, document: context.document, require: () => phrases.exports };
  vm.runInNewContext(localeScript, locale);
  vm.runInNewContext(compiled, {
    ...context,
    require: spec => {
      if (spec === './portal-locale') return locale.exports;
      if (context.require) return context.require(spec);
      throw new Error(`Unexpected import: ${spec}`);
    },
  });
}
