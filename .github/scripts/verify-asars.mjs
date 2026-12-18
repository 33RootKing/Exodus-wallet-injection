import { readFileSync } from "node:fs";
import { readAsarPackageInfo, sha256Buffer } from "./zip.mjs";

const [rawPath, patchedPath, version] = process.argv.slice(2);
if (!rawPath || !patchedPath || !version) {
  throw new Error("usage: verify-asars.mjs <raw.asar> <patched.asar> <version>");
}

function fail(message) {
  throw new Error(message);
}

const rawBuf = readFileSync(rawPath);
const patchedBuf = readFileSync(patchedPath);
const rawInfo = readAsarPackageInfo(rawBuf);
const patchedInfo = readAsarPackageInfo(patchedBuf);

if (String(rawInfo.pkg.version).trim() !== version) fail("raw asar version mismatch");
if (String(patchedInfo.pkg.version).trim() !== version) fail("patched asar version mismatch");
if (!/^exodus$/i.test(String(rawInfo.pkg.name || rawInfo.pkg.productName || ""))) {
  fail("raw asar is not Exodus");
}
if (!/^exodus$/i.test(String(patchedInfo.pkg.name || patchedInfo.pkg.productName || ""))) {
  fail("patched asar is not Exodus");
}
if (rawInfo.fileCount !== patchedInfo.fileCount) {
  fail(`file count changed: raw=${rawInfo.fileCount} patched=${patchedInfo.fileCount}`);
}

const rawHash = sha256Buffer(rawBuf);
const patchedHash = sha256Buffer(patchedBuf);
if (rawHash === patchedHash) fail("raw and patched asar are identical");

console.log(`Raw asar: ${rawHash} size=${rawBuf.length} files=${rawInfo.fileCount}`);
console.log(`Patched asar: ${patchedHash} size=${patchedBuf.length} files=${patchedInfo.fileCount}`);
console.log(`Asar verification passed for ${version}`);
