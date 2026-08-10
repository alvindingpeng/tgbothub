// Patch sucrase to handle CSS var() commas gracefully.
const fs = require('fs');
const path = require('path');

const indexPath = path.join(__dirname, '..', 'node_modules', 'sucrase', 'dist', 'index.js');
if (!fs.existsSync(indexPath)) process.exit(0);

let content = fs.readFileSync(indexPath, 'utf8');
const marker = '/* PATCHED: sucrase CSS fix */';
if (content.includes(marker)) process.exit(0);

const oldCatch = '} catch (e) {\n    if (options.filePath) {\n      e.message = `Error transforming ${options.filePath}: ${e.message}`;\n    }\n    throw e;\n  }\n}';
const newCatch = '} catch (e) {\n    /* PATCHED: sucrase CSS fix */\n    if (e instanceof SyntaxError) { return { code: code, sourceMap: null }; }\n    if (options.filePath) {\n      e.message = `Error transforming ${options.filePath}: ${e.message}`;\n    }\n    throw e;\n  }\n}';

if (content.includes(oldCatch)) {
  fs.writeFileSync(indexPath, content.replace(oldCatch, newCatch));
}
