import { readFileSync } from "node:fs";

const releasesFile = process.argv[2];
if (!releasesFile) throw new Error("usage: detect-release.mjs <releases.html>");

const html = readFileSync(releasesFile, "utf8");
const versions = new Set();
for (const match of html.matchAll(/exodus-windows-x64-(\d+\.\d+\.\d+)\.exe/g)) {
  versions.add(match[1]);
}
if (versions.size === 0) throw new Error("no Windows Exodus release URL found in releases page");

const compare = (a, b) => {
  const pa = a.split(".").map(Number);
  const pb = b.split(".").map(Number);
  for (let i = 0; i < 3; i++) if (pa[i] !== pb[i]) return pa[i] - pb[i];
  return 0;
};
const latest = [...versions].sort(compare).at(-1);
console.log(latest);
