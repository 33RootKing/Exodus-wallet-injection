import { lstatSync, readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { createHash } from "node:crypto";

const [actualDir, referenceDir, allowedArg] = process.argv.slice(2);
if (!actualDir || !referenceDir || !allowedArg) {
  throw new Error("usage: verify-tree.mjs <actualDir> <referenceDir> <allowedChangedCsv|->");
}

function fail(message) {
  throw new Error(message);
}

function walkFiles(root, current = root, out = new Map()) {
  const entries = readdirSync(current, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
  for (const entry of entries) {
    const full = join(current, entry.name);
    const stat = lstatSync(full);
    if (stat.isSymbolicLink()) fail(`symlink not allowed in app tree: ${full}`);
    if (stat.isDirectory()) {
      walkFiles(root, full, out);
    } else if (stat.isFile()) {
      const rel = relative(root, full).split(sep).join("/");
      const hash = createHash("sha256").update(readFileSync(full)).digest("hex");
      out.set(rel, { hash, size: stat.size });
    } else {
      fail(`unsupported file type in app tree: ${full}`);
    }
  }
  return out;
}

const actual = walkFiles(actualDir);
const reference = walkFiles(referenceDir);
const allowed = allowedArg === "-" ? new Set() : new Set(allowedArg.split(",").map((v) => v.trim()).filter(Boolean));

for (const [rel, ref] of reference) {
  const cur = actual.get(rel);
  if (!cur) fail(`missing file in actual tree: ${rel}`);
  const changed = cur.hash !== ref.hash;
  if (!changed) continue;
  if (!allowed.has(rel)) fail(`unexpected modified file: ${rel}`);
}

for (const rel of actual.keys()) {
  if (!reference.has(rel)) fail(`unexpected extra file: ${rel}`);
}

const changedFiles = [];
for (const [rel, ref] of reference) {
  const cur = actual.get(rel);
  if (cur && cur.hash !== ref.hash) changedFiles.push(rel);
}
for (const rel of allowed) {
  if (!reference.has(rel)) fail(`allowed changed path missing from reference tree: ${rel}`);
  if (!actual.has(rel)) fail(`allowed changed path missing from actual tree: ${rel}`);
  if (!changedFiles.includes(rel)) fail(`expected patch did not modify: ${rel}`);
}
if (allowed.size === 0 && changedFiles.length !== 0) {
  fail(`trees should be identical but changed: ${changedFiles.join(", ")}`);
}

console.log(`PASS tree comparison: ${actual.size} files, changed=${changedFiles.length}${changedFiles.length ? ` (${changedFiles.join(", ")})` : ""}`);
