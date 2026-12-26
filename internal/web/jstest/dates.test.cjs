// Tests for the date and time helpers in static/js/components.js.
const test = require("node:test");
const assert = require("node:assert");
const c = require("../static/js/components.js");

test("parseDate reads what people type and rejects impossible dates", () => {
  for (const s of ["10/03/2027", "10/3/2027", "10032027", "2027-03-10", " 10.03.2027 "]) {
    assert.deepStrictEqual(c.parseDate(s), { y: 2027, m: 3, d: 10 }, s);
  }
  for (const s of ["", "31/02/2027", "10/13/2027", "10/03/27", "abc", "29/02/2027"]) {
    assert.strictEqual(c.parseDate(s), null, s);
  }
  assert.deepStrictEqual(c.parseDate("29/02/2028"), { y: 2028, m: 2, d: 29 });
});

test("formatDate pads day and month", () => {
  assert.strictEqual(c.formatDate({ y: 2027, m: 3, d: 1 }), "01/03/2027");
});

test("maskDate adds the slashes while typing and keeps only digits", () => {
  assert.strictEqual(c.maskDate("1"), "1");
  assert.strictEqual(c.maskDate("10"), "10");
  assert.strictEqual(c.maskDate("100"), "10/0");
  assert.strictEqual(c.maskDate("1003"), "10/03");
  assert.strictEqual(c.maskDate("10032"), "10/03/2");
  assert.strictEqual(c.maskDate("10/03/2027x9"), "10/03/2027");
  assert.strictEqual(c.maskDate("ab"), "");
});

test("monthGrid starts on Monday and fills 6 weeks", () => {
  const g = c.monthGrid(2027, 3); // 1 March 2027 is a Monday
  assert.strictEqual(g.length, 42);
  assert.deepStrictEqual(g[0], { y: 2027, m: 3, d: 1, outside: false });
  const sep = c.monthGrid(2026, 9); // 1 September 2026 is a Tuesday
  assert.deepStrictEqual(sep[0], { y: 2026, m: 8, d: 31, outside: true });
  assert.deepStrictEqual(sep[1], { y: 2026, m: 9, d: 1, outside: false });
});

test("addDays and addMonths cross month and year and clamp the day", () => {
  assert.deepStrictEqual(c.addDays({ y: 2026, m: 12, d: 31 }, 1), { y: 2027, m: 1, d: 1 });
  assert.deepStrictEqual(c.addDays({ y: 2027, m: 3, d: 1 }, -1), { y: 2027, m: 2, d: 28 });
  assert.deepStrictEqual(c.addMonths({ y: 2027, m: 1, d: 31 }, 1), { y: 2027, m: 2, d: 28 });
  assert.deepStrictEqual(c.addMonths({ y: 2027, m: 1, d: 15 }, -1), { y: 2026, m: 12, d: 15 });
  assert.strictEqual(c.compareDates({ y: 2027, m: 3, d: 1 }, { y: 2027, m: 2, d: 28 }), 1);
});

test("time: mask, parse, step and the list", () => {
  assert.strictEqual(c.maskTime("6"), "6");
  assert.strictEqual(c.maskTime("063"), "06:3");
  assert.strictEqual(c.maskTime("0630"), "06:30");
  assert.strictEqual(c.parseTime("6:30"), 390);
  assert.strictEqual(c.parseTime("0630"), 390);
  assert.strictEqual(c.parseTime("24:00"), null);
  assert.strictEqual(c.parseTime("10:60"), null);
  assert.strictEqual(c.formatTime(390), "06:30");
  assert.strictEqual(c.stepTime(390, 15, 1), 405);
  assert.strictEqual(c.stepTime(400, 15, 1), 405); // snaps to the step
  assert.strictEqual(c.stepTime(400, 15, -1), 390);
  assert.strictEqual(c.stepTime(1435, 15, 1), 0); // wraps around midnight
  assert.strictEqual(c.stepTime(0, 15, -1), 1425);
  assert.strictEqual(c.timeList(30).length, 48);
});
