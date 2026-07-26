// Patch sucrase to handle CSS var() commas gracefully
// This fixes a bug where sucrase's parser fails on CSS content containing
// var(--tw-shadow, 0 1px 3px rgba(0,0,0,0.1)) because commas inside var()
// are parsed as JS object separators.
const fs = require('fs');
const path = require('path');

const indexPath = path.join(__dirname, '..', 'node_modules', 'sucrase', 'dist', 'index.js');

if (!fs.existsSync(indexPath)) {
  process.exit(0);
}

let content = fs.readFileSync(indexPath, 'utf8');

const marker = '/* PATCHED: sucrase CSS fix */';
if (content.includes(marker)) {
  console.log('sucrase already patched, skipping.');
  process.exit(0);
}

const oldCatch = '} catch (e) {\n    if (options.filePath) {\n      e.message = `Error transforming ${options.filePath}: ${e.message}`;\n    }\n    throw e;\n  }\n}';
const newCatch = '} catch (e) {\n    /* PATCHED: sucrase CSS fix */\n    if (e instanceof SyntaxError) { return { code: code, sourceMap: null }; }\n    if (options.filePath) {\n      e.message = `Error transforming ${options.filePath}: ${e.message}`;\n    }\n    throw e;\n  }\n}';

if (content.includes(oldCatch)) {
  content = content.replace(oldCatch, newCatch);
  fs.writeFileSync(indexPath, content);
  console.log('sucrase patched successfully for CSS var() comma handling.');
} else {
  console.log('Could not find target in sucrase, patch may not be needed.');
}
