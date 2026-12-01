// Tests for the hand-written ZIP writer and the names a phone is given.
// Run with `node --test frontend/drop/` (no dependencies, no DOM).

const test = require('node:test');
const assert = require('node:assert/strict');

const { crc32, safeName, saveName, buildZip } = require('./dropzip.js');

const bytes = (text) => new TextEncoder().encode(text);

test('crc32 matches the published check value', () => {
  assert.equal(crc32(bytes('123456789')), 0xcbf43926);
  assert.equal(crc32(new Uint8Array(0)), 0);
});

test('safeName strips separators and control characters', () => {
  const used = new Set();
  assert.equal(safeName({ name: '../../etc/passwd' }, 0, used), '.._.._etc_passwd');
  assert.equal(safeName({ name: 'a\u0000b.png' }, 1, used), 'a_b.png');
  assert.equal(safeName({ name: '..' }, 2, used), 'photo-3');
  assert.equal(safeName({ name: '' }, 3, used), 'photo-4');
});

test('safeName keeps names unique inside one archive', () => {
  const used = new Set();
  assert.equal(safeName({ name: 'IMG_1.jpg' }, 0, used), 'IMG_1.jpg');
  assert.equal(safeName({ name: 'IMG_1.jpg' }, 1, used), 'IMG_1-2.jpg');
  assert.equal(safeName({ name: 'IMG_1.jpg' }, 2, used), 'IMG_1-3.jpg');
});

test('a converted HEIC is saved with a .jpg name', () => {
  const used = new Set();
  assert.equal(saveName({ name: 'IMG_2231.heic', jpeg: '/x?jpeg=1' }, 0, used), 'IMG_2231.jpg');
  assert.equal(saveName({ name: 'IMG_2231.JPG' }, 1, used), 'IMG_2231.JPG');
});

test('buildZip writes a readable end-of-central-directory record', async () => {
  const files = [
    { name: 'a.txt', arrayBuffer: async () => bytes('hello').buffer },
    { name: 'b.txt', arrayBuffer: async () => bytes('world!').buffer },
  ];
  const blob = await buildZip(files);
  const zip = new Uint8Array(await blob.arrayBuffer());
  const view = new DataView(zip.buffer);

  assert.equal(blob.type, 'application/zip');
  assert.equal(view.getUint32(0, true), 0x04034b50, 'local file header');
  assert.equal(view.getUint32(zip.length - 22, true), 0x06054b50, 'end record');
  assert.equal(view.getUint16(zip.length - 22 + 10, true), 2, 'two entries');
  // Stored: a local header and a central record per entry (each with the
  // name), the payload, and the 22-byte end record.
  const expected = [['a.txt', 5], ['b.txt', 6]]
    .reduce((sum, [name, size]) => sum + 30 + name.length + size + 46 + name.length, 0) + 22;
  assert.equal(zip.length, expected);
});

test('buildZip keeps entry names unique', async () => {
  const files = [
    { name: 'same.jpg', arrayBuffer: async () => bytes('one').buffer },
    { name: 'same.jpg', arrayBuffer: async () => bytes('two').buffer },
  ];
  const blob = await buildZip(files);
  const zip = new Uint8Array(await blob.arrayBuffer());
  const text = new TextDecoder('latin1').decode(zip);
  assert.ok(text.includes('same.jpg'));
  assert.ok(text.includes('same-2.jpg'));
});
