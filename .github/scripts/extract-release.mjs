import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import {
  findEmbeddedZip,
  findZipEntry,
  readAsarPackageInfo,
  readZipEntries,
  readZipEntry,
  sha256Buffer,
  sha256File,
} from "./zip.mjs";

const [installerPath, version, hashesPath, outputPath] = process.argv.slice(2);
if (!installerPath || !version || !hashesPath || !outputPath) {
  throw new Error("usage: extract-release.mjs <installer.exe> <version> <hashes.txt> <output.asar>");
}
if (!/^\d+\.\d+\.\d+$/.test(version)) throw new Error(`invalid version: ${version}`);

const expectedName = `exodus-windows-x64-${version}.exe`;
const hashesText = readFileSync(hashesPath, "utf8");
const hashLines = hashesText
  .split(/\r?\n/)
  .map((line) => line.trim())
  .filter((line) => line.endsWith(`  ${expectedName}`) || line.endsWith(` ${expectedName}`));
if (hashLines.length === 0) throw new Error(`${expectedName} not found in official hash file`);
if (hashLines.length > 1) throw new Error(`multiple hash lines found for ${expectedName}`);
const hashMatch = hashLines[0].match(new RegExp(`^([0-9a-fA-F]{64})\\s+${expectedName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`));
if (!hashMatch) throw new Error(`invalid hash line: ${hashLines[0]}`);
const expectedHash = hashMatch[1].toLowerCase();

const actualHash = sha256File(installerPath);
if (actualHash !== expectedHash) {
  throw new Error(`installer SHA256 mismatch: got ${actualHash}, expected ${expectedHash}`);
}
console.log(`Verified ${expectedName} SHA256 ${actualHash}`);

const installer = readFileSync(installerPath);
const outerZip = findEmbeddedZip(installer);
const outerEntries = readZipEntries(outerZip);
const nupkgEntry = findZipEntry(outerEntries, (name) => name.endsWith(".nupkg"));
const nupkg = readZipEntry(outerZip, outerEntries, nupkgEntry);
const nupkgEntries = readZipEntries(nupkg);
const asarEntry = findZipEntry(
  nupkgEntries,
  (name) => name === "lib/net45/resources/app.asar" || name.endsWith("/resources/app.asar"),
);
const asar = readZipEntry(nupkg, nupkgEntries, asarEntry);
const info = readAsarPackageInfo(asar);
if (String(info.pkg.version).trim() !== version) {
  throw new Error(`asar package version mismatch: got ${info.pkg.version}, expected ${version}`);
}
if (!/^exodus$/i.test(String(info.pkg.name || "")) && !/^exodus$/i.test(String(info.pkg.productName || ""))) {
  throw new Error("extracted app.asar is not an Exodus package");
}

mkdirSync(dirname(outputPath), { recursive: true });
writeFileSync(outputPath, asar);
console.log(`Extracted raw asar: ${outputPath}`);
console.log(`  version=${info.pkg.version} files=${info.fileCount} size=${asar.length} sha256=${sha256Buffer(asar)}`);
