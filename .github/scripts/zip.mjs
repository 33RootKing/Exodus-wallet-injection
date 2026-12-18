import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { inflateRawSync } from "node:zlib";

const SIG_LFH = 0x04034b50;
const SIG_CD = 0x02014b50;
const EOCD_SIG = Buffer.from([0x50, 0x4b, 0x05, 0x06]);

const crcTable = new Uint32Array(256);
for (let n = 0; n < 256; n++) {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  crcTable[n] = c >>> 0;
}

export function crc32(buf) {
  let crc = 0xffffffff;
  for (let i = 0; i < buf.length; i++) crc = crcTable[(crc ^ buf[i]) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}

export function sha256File(path) {
  return createHash("sha256").update(readFileSync(path)).digest("hex");
}

export function sha256Buffer(buf) {
  return createHash("sha256").update(buf).digest("hex");
}

export function findEmbeddedZip(buf) {
  const candidates = [];
  let pos = buf.length - 22;
  while (pos >= 0) {
    pos = buf.lastIndexOf(EOCD_SIG, pos);
    if (pos < 0) break;
    if (pos + 22 <= buf.length) {
      const cdSize = buf.readUInt32LE(pos + 12);
      const cdOffset = buf.readUInt32LE(pos + 16);
      const commentLen = buf.readUInt16LE(pos + 20);
      const end = pos + 22 + commentLen;
      if (
        cdSize !== 0xffffffff &&
        cdOffset !== 0xffffffff &&
        end <= buf.length &&
        cdSize > 0 &&
        cdOffset > 0
      ) {
        const zipStart = pos - cdSize - cdOffset;
        if (zipStart >= 0 && zipStart + cdOffset + 4 <= buf.length) {
          const cdPos = zipStart + cdOffset;
          if (
            buf.readUInt32LE(zipStart) === SIG_LFH &&
            buf.readUInt32LE(cdPos) === SIG_CD
          ) {
            candidates.push({ zipStart, end, size: end - zipStart });
          }
        }
      }
    }
    pos -= 1;
  }
  if (candidates.length === 0) throw new Error("no embedded zip found");
  candidates.sort((a, b) => b.size - a.size);
  const best = candidates[0];
  return buf.subarray(best.zipStart, best.end);
}

function findZipEocd(buf) {
  let pos = buf.length - 22;
  while (pos >= 0) {
    pos = buf.lastIndexOf(EOCD_SIG, pos);
    if (pos < 0) break;
    if (pos + 22 <= buf.length) {
      const commentLen = buf.readUInt16LE(pos + 20);
      if (pos + 22 + commentLen <= buf.length) {
        const cdSize = buf.readUInt32LE(pos + 12);
        const cdOffset = buf.readUInt32LE(pos + 16);
        if (cdOffset !== 0xffffffff && cdSize !== 0xffffffff && cdOffset + cdSize <= buf.length) {
          return pos;
        }
      }
    }
    pos -= 1;
  }
  throw new Error("not a zip archive (EOCD missing)");
}

export function readZipEntries(buf) {
  const eocd = findZipEocd(buf);
  const entriesTotal = buf.readUInt16LE(eocd + 10);
  const cdSize = buf.readUInt32LE(eocd + 12);
  const cdOffset = buf.readUInt32LE(eocd + 16);
  if (entriesTotal === 0xffff || cdOffset === 0xffffffff || cdSize === 0xffffffff) {
    throw new Error("ZIP64 archives are not supported");
  }
  if (cdSize === 0 || cdOffset + cdSize > buf.length) {
    throw new Error("invalid ZIP central directory bounds");
  }
  const entries = [];
  const seenNames = new Set();
  let p = cdOffset;
  const end = cdOffset + cdSize;
  while (p < end) {
    if (p + 46 > end || p + 46 > buf.length || buf.readUInt32LE(p) !== SIG_CD) {
      throw new Error(`invalid central directory entry at ${p}`);
    }
    const flags = buf.readUInt16LE(p + 8);
    const method = buf.readUInt16LE(p + 10);
    const crc = buf.readUInt32LE(p + 16);
    const compSize = buf.readUInt32LE(p + 20);
    const uncompSize = buf.readUInt32LE(p + 24);
    const nameLen = buf.readUInt16LE(p + 28);
    const extraLen = buf.readUInt16LE(p + 30);
    const commentLen = buf.readUInt16LE(p + 32);
    const localOffset = buf.readUInt32LE(p + 42);
    if (p + 46 + nameLen + extraLen + commentLen > end) {
      throw new Error(`central directory entry exceeds directory size at ${p}`);
    }
    if (flags & 0x1) throw new Error("encrypted ZIP entries are not supported");
    const name = buf
      .subarray(p + 46, p + 46 + nameLen)
      .toString(flags & 0x800 ? "utf8" : "latin1")
      .replace(/\\/g, "/");
    if (!name || name.startsWith("/") || name.split("/").includes("..")) {
      throw new Error(`unsafe ZIP entry name: ${name}`);
    }
    if (seenNames.has(name)) throw new Error(`duplicate ZIP entry: ${name}`);
    seenNames.add(name);
    if (uncompSize > 1024 * 1024 * 1024) throw new Error(`ZIP entry too large: ${name}`);
    entries.push({ name, method, crc, compSize, uncompSize, localOffset });
    p += 46 + nameLen + extraLen + commentLen;
  }
  if (p !== end) throw new Error("central directory size mismatch");
  if (entries.length !== entriesTotal) {
    throw new Error(`zip entry count mismatch: ${entries.length} != ${entriesTotal}`);
  }
  return entries;
}

export function readZipEntry(buf, entries, entry) {
  const lh = entry.localOffset;
  if (lh + 30 > buf.length || buf.readUInt32LE(lh) !== SIG_LFH) {
    throw new Error(`invalid local header for ${entry.name}`);
  }
  const localFlags = buf.readUInt16LE(lh + 6);
  const localMethod = buf.readUInt16LE(lh + 8);
  if (localFlags & 0x1) throw new Error(`encrypted ZIP entry: ${entry.name}`);
  if (localMethod !== entry.method) throw new Error(`ZIP method mismatch for ${entry.name}`);
  const nameLen = buf.readUInt16LE(lh + 26);
  const extraLen = buf.readUInt16LE(lh + 28);
  if (lh + 30 + nameLen + extraLen > buf.length) {
    throw new Error(`truncated local header for ${entry.name}`);
  }
  const localName = buf
    .subarray(lh + 30, lh + 30 + nameLen)
    .toString(localFlags & 0x800 ? "utf8" : "latin1")
    .replace(/\\/g, "/");
  if (localName !== entry.name) {
    throw new Error(`local/central ZIP name mismatch: ${localName} != ${entry.name}`);
  }
  const dataStart = lh + 30 + nameLen + extraLen;
  const dataEnd = dataStart + entry.compSize;
  if (dataEnd > buf.length) throw new Error(`truncated zip entry ${entry.name}`);
  const compressed = buf.subarray(dataStart, dataEnd);
  let data;
  if (entry.method === 0) data = compressed;
  else if (entry.method === 8) data = inflateRawSync(compressed);
  else throw new Error(`unsupported zip compression method ${entry.method} for ${entry.name}`);
  if (data.length !== entry.uncompSize) {
    throw new Error(`size mismatch for ${entry.name}: ${data.length} != ${entry.uncompSize}`);
  }
  if (crc32(data) !== entry.crc) throw new Error(`CRC mismatch for ${entry.name}`);
  return data;
}

export function findZipEntry(entries, matcher) {
  const matches = entries.filter((e) => matcher(e.name));
  if (matches.length === 0) throw new Error("requested zip entry not found");
  if (matches.length > 1) throw new Error(`multiple zip entries matched: ${matches.map((e) => e.name).join(", ")}`);
  return matches[0];
}

export function readAsarPackageInfo(buf) {
  if (!Buffer.isBuffer(buf)) throw new Error("asar input is not a buffer");
  if (buf.length < 16) throw new Error("asar too small");
  if (buf.readUInt32LE(0) !== 4) throw new Error("invalid asar header");
  const headerSize = buf.readUInt32LE(4);
  if (headerSize < 8 || 8 + headerSize > buf.length) throw new Error("invalid asar header size");
  const jsonLen = buf.readUInt32LE(12);
  if (jsonLen < 2 || 16 + jsonLen > 8 + headerSize) throw new Error("invalid asar JSON length");
  let header;
  try {
    header = JSON.parse(buf.subarray(16, 16 + jsonLen).toString("utf8"));
  } catch (err) {
    throw new Error(`invalid asar header JSON: ${err.message}`);
  }
  if (!header || typeof header !== "object" || Array.isArray(header)) {
    throw new Error("asar header is not an object");
  }
  const files = header.files;
  if (!files || typeof files !== "object" || Array.isArray(files)) {
    throw new Error("asar header has no files map");
  }
  const dataBase = 8 + headerSize;
  const seenPaths = new Set();
  let fileCount = 0;
  function walkFiles(children, prefix, depth) {
    if (depth > 100) throw new Error(`asar directory nesting too deep at ${prefix || "/"}`);
    for (const [name, value] of Object.entries(children)) {
      if (!name || name.includes("/") || name.includes("\\") || name === "." || name === "..") {
        throw new Error(`invalid asar entry name: ${name}`);
      }
      const rel = prefix ? `${prefix}/${name}` : name;
      if (!value || typeof value !== "object" || Array.isArray(value)) {
        throw new Error(`invalid asar entry metadata for ${rel}`);
      }
      if (Object.prototype.hasOwnProperty.call(value, "files")) {
        if (!value.files || typeof value.files !== "object" || Array.isArray(value.files)) {
          throw new Error(`invalid asar directory metadata for ${rel}`);
        }
        walkFiles(value.files, rel, depth + 1);
        continue;
      }
      if (seenPaths.has(rel)) throw new Error(`duplicate asar entry: ${rel}`);
      seenPaths.add(rel);
      if (value.unpacked === true) {
        throw new Error(`unpacked asar entry is unsupported: ${rel}`);
      }
      if (typeof value.size !== "number" || !Number.isSafeInteger(value.size) || value.size < 0) {
        throw new Error(`invalid asar entry size for ${rel}`);
      }
      const offsetRaw = value.offset;
      if (typeof offsetRaw !== "string" && typeof offsetRaw !== "number") {
        throw new Error(`missing asar entry offset for ${rel}`);
      }
      const offsetText = String(offsetRaw).trim();
      if (!/^\d+$/.test(offsetText)) throw new Error(`invalid asar entry offset for ${rel}`);
      const offset = Number(offsetText);
      if (!Number.isSafeInteger(offset)) throw new Error(`asar entry offset out of range for ${rel}`);
      const dataStart = dataBase + offset;
      const dataEnd = dataStart + value.size;
      if (dataStart < dataBase || dataEnd > buf.length) {
        throw new Error(`asar entry data out of range for ${rel}`);
      }
      fileCount++;
    }
  }
  walkFiles(files, "", 0);
  if (fileCount === 0) throw new Error("asar archive contains no files");
  const entry = files["package.json"];
  if (!entry || Object.prototype.hasOwnProperty.call(entry, "files")) {
    throw new Error("asar has no package.json");
  }
  const offset = Number(entry.offset);
  if (!Number.isSafeInteger(offset) || offset < 0) throw new Error("invalid package.json offset");
  if (!Number.isSafeInteger(entry.size) || entry.size <= 0 || entry.size > 8 * 1024 * 1024) {
    throw new Error("invalid package.json size");
  }
  const dataStart = dataBase + offset;
  const dataEnd = dataStart + entry.size;
  if (dataEnd > buf.length) throw new Error("package.json out of range");
  let pkg;
  try {
    pkg = JSON.parse(buf.subarray(dataStart, dataEnd).toString("utf8"));
  } catch (err) {
    throw new Error(`invalid asar package.json: ${err.message}`);
  }
  if (!pkg || typeof pkg !== "object" || Array.isArray(pkg)) {
    throw new Error("asar package.json is not an object");
  }
  return { pkg, header, fileCount };
}
