const test = require("node:test");
const assert = require("node:assert");
const path = require("node:path");
const { mask } = require("../static/js/components.js");
const cases = require(path.join(__dirname, "testdata/masks.json"));

test("masks match the shared examples", () => {
  for (const c of cases) assert.strictEqual(mask(c.mask, c.typed), c.shown, `${c.mask} ${JSON.stringify(c.typed)}`);
});

test("unknown mask keeps the text", () => {
  assert.strictEqual(mask("nope", " a b "), " a b ");
});

const { settle, caretAfter } = require("../static/js/components.js");

test("settle drops what typing left half-done", () => {
  assert.strictEqual(settle("money", "12.000,"), "12.000");
  assert.strictEqual(settle("decimal", "6,"), "6");
  assert.strictEqual(settle("codes", "GRU, "), "GRU");
  assert.strictEqual(settle("money", "1234"), "1.234");
});

test("caret stays after the same digit when dots appear", () => {
  // typed "1234|" → "1.234|"
  assert.strictEqual(caretAfter("money", "1.234", 4), 5);
  // caret after the "2" in "12345" → "12.3|45" becomes after "2": "12|.345"
  assert.strictEqual(caretAfter("money", "12.345", 2), 2);
  assert.strictEqual(caretAfter("money", "12.345", 0), 0);
  assert.strictEqual(caretAfter("codes", "GRU, VCP", 4), 6);
  // "12,|" keeps the caret after the typed comma
  assert.strictEqual(caretAfter("money", "12,", 3), 3);
});
