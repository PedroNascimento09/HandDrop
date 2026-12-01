// The ZIP writer and the file-name rules the drop page hands to a phone.
//
// They live in their own file for one reason: they can then be tested with
// `node --test` and no DOM, and the hand-written ZIP (CRC32, local headers,
// central directory, end record) is exactly the code that deserves a test.
// The page loads this file before drop.js and reads `window.HandDropZip`.
((global) => {
  'use strict';

  const crcTable = (() => {
    const table = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
      table[n] = c >>> 0;
    }
    return table;
  })();

  const crc32 = (bytes) => {
    let crc = 0xffffffff;
    for (let i = 0; i < bytes.length; i++) crc = crcTable[(crc ^ bytes[i]) & 0xff] ^ (crc >>> 8);
    return (crc ^ 0xffffffff) >>> 0;
  };

  const safeName = (file, index, used) => {
    let name = String(file.name || '')
      .replace(/[\\/:*?"<>|\u0000-\u001f]/g, '_')
      .replace(/^\.+$/, '')
      .trim();
    if (!name) name = `photo-${index + 1}`;
    if (!used.has(name)) {
      used.add(name);
      return name;
    }
    const dot = name.lastIndexOf('.');
    const stem = dot > 0 ? name.slice(0, dot) : name;
    const ext = dot > 0 ? name.slice(dot) : '';
    let suffix = index + 1;
    let candidate = `${stem}-${suffix}${ext}`;
    while (used.has(candidate)) candidate = `${stem}-${++suffix}${ext}`;
    used.add(candidate);
    return candidate;
  };

  // A HEIC photo arrives as a JPEG, so its saved name must say .jpg too;
  // otherwise Android may hand a perfectly good JPEG to a HEIC-only viewer.
  const saveName = (file, index, used) => {
    if (!file.jpeg) return safeName(file, index, used);
    const stem = String(file.name || '').replace(/\.(heic|heif)$/i, '') || `photo-${index + 1}`;
    return safeName({ ...file, name: `${stem}.jpg` }, index, used);
  };

  // Stored, not deflated: photos and videos are already compressed, and every
  // browser can unpack it. The archive is built locally so the phone gets one
  // deterministic download instead of a prompt per file.
  const buildZip = async (files) => {
    const encoder = new TextEncoder();
    const parts = [];
    const central = [];
    const used = new Set();
    let offset = 0;

    for (let index = 0; index < files.length; index++) {
      const file = files[index];
      const data = new Uint8Array(await file.arrayBuffer());
      const name = encoder.encode(safeName(file, index, used));
      const crc = crc32(data);
      const local = new Uint8Array(30 + name.length);
      const localView = new DataView(local.buffer);
      localView.setUint32(0, 0x04034b50, true);
      localView.setUint16(4, 20, true);
      localView.setUint16(6, 0x0800, true);
      localView.setUint16(8, 0, true);
      localView.setUint16(10, 0, true);
      localView.setUint16(12, 0x0021, true);
      localView.setUint32(14, crc, true);
      localView.setUint32(18, data.length, true);
      localView.setUint32(22, data.length, true);
      localView.setUint16(26, name.length, true);
      localView.setUint16(28, 0, true);
      local.set(name, 30);
      parts.push(local, data);
      central.push({ name, crc, size: data.length, offset });
      offset += local.length + data.length;
    }

    const centralStart = offset;
    for (const entry of central) {
      const header = new Uint8Array(46 + entry.name.length);
      const view = new DataView(header.buffer);
      view.setUint32(0, 0x02014b50, true);
      view.setUint16(4, 20, true);
      view.setUint16(6, 20, true);
      view.setUint16(8, 0x0800, true);
      view.setUint16(10, 0, true);
      view.setUint16(12, 0, true);
      view.setUint16(14, 0x0021, true);
      view.setUint32(16, entry.crc, true);
      view.setUint32(20, entry.size, true);
      view.setUint32(24, entry.size, true);
      view.setUint16(28, entry.name.length, true);
      view.setUint16(30, 0, true);
      view.setUint16(32, 0, true);
      view.setUint16(34, 0, true);
      view.setUint16(36, 0, true);
      view.setUint32(38, 0, true);
      view.setUint32(42, entry.offset, true);
      header.set(entry.name, 46);
      parts.push(header);
      offset += header.length;
    }

    const centralSize = offset - centralStart;
    const end = new Uint8Array(22);
    const endView = new DataView(end.buffer);
    endView.setUint32(0, 0x06054b50, true);
    endView.setUint16(8, central.length, true);
    endView.setUint16(10, central.length, true);
    endView.setUint32(12, centralSize, true);
    endView.setUint32(16, centralStart, true);
    parts.push(end);

    return new Blob(parts, { type: 'application/zip' });
  };

  const api = { crc32, safeName, saveName, buildZip };
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  } else {
    global.HandDropZip = api;
  }
})(typeof globalThis === 'undefined' ? window : globalThis);
