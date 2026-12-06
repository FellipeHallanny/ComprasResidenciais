import { registerHooks } from 'node:module';
import { existsSync } from 'node:fs';
import { fileURLToPath, pathToFileURL } from 'node:url';
import path from 'node:path';

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (
      (specifier.startsWith('./') || specifier.startsWith('../')) &&
      !path.extname(specifier) &&
      context.parentURL
    ) {
      const baseDir = path.dirname(fileURLToPath(context.parentURL));
      const tsCandidate = path.resolve(baseDir, `${specifier}.ts`);
      if (existsSync(tsCandidate)) {
        return nextResolve(pathToFileURL(tsCandidate).href, context);
      }
      const indexCandidate = path.resolve(baseDir, specifier, 'index.ts');
      if (existsSync(indexCandidate)) {
        return nextResolve(pathToFileURL(indexCandidate).href, context);
      }
    }
    return nextResolve(specifier, context);
  },
});
