import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";

const [readmePath, version, rawPath, patchedPath] = process.argv.slice(2);
if (!readmePath || !version || !rawPath || !patchedPath) {
  throw new Error("usage: update-readme.mjs <README.md> <version> <raw.asar> <patched.asar>");
}
if (!/^\d+\.\d+\.\d+$/.test(version)) throw new Error(`invalid version: ${version}`);

function fileInfo(path) {
  const data = readFileSync(path);
  return {
    size: data.length.toLocaleString("en-US"),
    sha256: createHash("sha256").update(data).digest("hex"),
  };
}

const raw = fileInfo(rawPath);
const patched = fileInfo(patchedPath);
const newRow =
  `| \`${version}\` | \`asars/raw/${version}.asar\` (${raw.size} bytes, SHA256 \`${raw.sha256}\`) | ` +
  `\`asars/patched/${version}.asar\` (${patched.size} bytes, SHA256 \`${patched.sha256}\`) |`;

const text = readFileSync(readmePath, "utf8");
const lines = text.split(/\r?\n/);
const headingIndex = lines.findIndex((line) => line.trim() === "## Current asar database");
if (headingIndex < 0) throw new Error("README section '## Current asar database' not found");

let nextHeading = -1;
for (let i = headingIndex + 1; i < lines.length; i++) {
  if (lines[i].startsWith("## ")) {
    nextHeading = i;
    break;
  }
}
const sectionEnd = nextHeading < 0 ? lines.length : nextHeading;
const headerOffset = lines
  .slice(headingIndex + 1, sectionEnd)
  .findIndex((line) => line.trim() === "| Version | Raw asar | Patched asar |");
if (headerOffset < 0) throw new Error("asar database table not found in README");
const tableStart = headingIndex + 1 + headerOffset;
if (!lines[tableStart + 1] || !/^\|\s*-+/.test(lines[tableStart + 1])) {
  throw new Error("asar database table separator not found in README");
}
let tableEnd = tableStart + 2;
const rows = new Map();
while (tableEnd < lines.length && lines[tableEnd].startsWith("|")) {
  const line = lines[tableEnd];
  const match = line.match(/^\|\s*`([^`]+)`/);
  if (!match) throw new Error("unexpected asar database table row: " + line);
  rows.set(match[1], line);
  tableEnd++;
}
rows.set(version, newRow);

function compareVersions(a, b) {
  const pa = a.split(".").map(Number);
  const pb = b.split(".").map(Number);
  for (let i = 0; i < 3; i++) {
    if (pa[i] !== pb[i]) return pb[i] - pa[i];
  }
  return 0;
}
const sortedRows = [...rows.entries()]
  .sort((a, b) => compareVersions(a[0], b[0]))
  .map((entry) => entry[1]);

const updated = [
  ...lines.slice(0, tableStart + 2),
  ...sortedRows,
  ...lines.slice(tableEnd),
].join("\n");
writeFileSync(readmePath, updated, "utf8");
console.log(`Updated README asar database table with version ${version}`);
