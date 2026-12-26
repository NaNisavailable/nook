import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const distDir = fileURLToPath(new URL('../dist', import.meta.url));
const assetsDir = join(distDir, 'assets');

const BUDGETS = {
  indexJsGzipBytes: 25 * 1024,
  indexCssGzipBytes: 14 * 1024,
  initialTotalGzipBytes: 38 * 1024,
};

function gzipSize(filePath) {
  return gzipSync(readFileSync(filePath), { level: 9 }).length;
}

function fmtKB(bytes) {
  return `${(bytes / 1024).toFixed(2)} KB`;
}

const files = readdirSync(assetsDir);
const indexJsFile = files.find((f) => /^index-.*\.js$/.test(f));
const indexCssFile = files.find((f) => /^index-.*\.css$/.test(f));

if (!indexJsFile || !indexCssFile) {
  console.error('Missing entry index-*.js or index-*.css in dist/assets');
  process.exit(1);
}

const htmlGzip = gzipSize(join(distDir, 'index.html'));
const jsGzip = gzipSize(join(assetsDir, indexJsFile));
const cssGzip = gzipSize(join(assetsDir, indexCssFile));
const totalGzip = htmlGzip + jsGzip + cssGzip;

console.log(`Initial gzip sizes (3 requests):`);
console.log(`  index.html       : ${fmtKB(htmlGzip)}`);
console.log(`  ${indexCssFile.padEnd(17)}: ${fmtKB(cssGzip)} (budget <= ${fmtKB(BUDGETS.indexCssGzipBytes)})`);
console.log(`  ${indexJsFile.padEnd(17)}: ${fmtKB(jsGzip)} (budget <= ${fmtKB(BUDGETS.indexJsGzipBytes)})`);
console.log(`  TOTAL            : ${fmtKB(totalGzip)} (budget <= ${fmtKB(BUDGETS.initialTotalGzipBytes)})`);

const failures = [];
if (jsGzip > BUDGETS.indexJsGzipBytes) {
  failures.push(`Entry JS gzip ${fmtKB(jsGzip)} exceeds budget ${fmtKB(BUDGETS.indexJsGzipBytes)}`);
}
if (cssGzip > BUDGETS.indexCssGzipBytes) {
  failures.push(`Entry CSS gzip ${fmtKB(cssGzip)} exceeds budget ${fmtKB(BUDGETS.indexCssGzipBytes)}`);
}
if (totalGzip > BUDGETS.initialTotalGzipBytes) {
  failures.push(`Initial total gzip ${fmtKB(totalGzip)} exceeds budget ${fmtKB(BUDGETS.initialTotalGzipBytes)}`);
}

if (failures.length > 0) {
  for (const msg of failures) console.error(`ERROR: ${msg}`);
  process.exit(1);
}
console.log('Bundle size budget check passed.');
