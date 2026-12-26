// Components. One registry: every element with data-c="<name>"
// (and every <select>) is initialised on load and again after each htmx swap.
(function (root) {
  "use strict";

  // ---------- Pure functions (tested in node) ----------

  function normalize(text) {
    return String(text || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase().trim();
  }

  // filterOptions returns the indexes of the options whose label contains the term (accent- and case-insensitive).
  function filterOptions(labels, term) {
    var t = normalize(term);
    var matches = [];
    labels.forEach(function (r, i) { if (!t || normalize(r).indexOf(t) !== -1) matches.push(i); });
    return matches;
  }

  // ---------- Dates and times (dd/mm/aaaa, hh:mm; months 1-12) ----------

  function pad(n) { return (n < 10 ? "0" : "") + n; }
  function daysIn(y, m) { return new Date(Date.UTC(y, m, 0)).getUTCDate(); }

  function parseDate(text) {
    var s = String(text || "").trim(), p;
    if (/^\d{4}-\d{2}-\d{2}$/.test(s)) p = [s.slice(8, 10), s.slice(5, 7), s.slice(0, 4)];
    else if (/^\d{8}$/.test(s)) p = [s.slice(0, 2), s.slice(2, 4), s.slice(4)];
    else p = s.split(/[\/.-]/);
    if (p.length !== 3 || !/^\d{1,2}$/.test(p[0]) || !/^\d{1,2}$/.test(p[1]) || !/^\d{4}$/.test(p[2])) return null;
    var d = +p[0], m = +p[1], y = +p[2];
    if (m < 1 || m > 12 || d < 1 || d > daysIn(y, m)) return null;
    return { y: y, m: m, d: d };
  }

  function formatDate(v) { return pad(v.d) + "/" + pad(v.m) + "/" + v.y; }

  // maskDate keeps the digits and puts the slashes in: "1003" → "10/03".
  function maskDate(text) {
    var n = String(text || "").replace(/\D/g, "").slice(0, 8);
    if (n.length > 4) return n.slice(0, 2) + "/" + n.slice(2, 4) + "/" + n.slice(4);
    if (n.length > 2) return n.slice(0, 2) + "/" + n.slice(2);
    return n;
  }

  function fromUTC(t) { return { y: t.getUTCFullYear(), m: t.getUTCMonth() + 1, d: t.getUTCDate() }; }
  function addDays(v, n) { return fromUTC(new Date(Date.UTC(v.y, v.m - 1, v.d + n))); }
  function addMonths(v, n) {
    var t = new Date(Date.UTC(v.y, v.m - 1 + n, 1)), y = t.getUTCFullYear(), m = t.getUTCMonth() + 1;
    return { y: y, m: m, d: Math.min(v.d, daysIn(y, m)) };
  }
  function compareDates(a, b) {
    var c = a.y - b.y || a.m - b.m || a.d - b.d;
    return c > 0 ? 1 : c < 0 ? -1 : 0;
  }

  // monthGrid is 6 weeks Monday to Sunday around the month; days of other months are "outside".
  function monthGrid(y, m) {
    var first = { y: y, m: m, d: 1 };
    var weekday = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7; // Monday = 0
    var start = addDays(first, -weekday), cells = [];
    for (var i = 0; i < 42; i++) {
      var v = addDays(start, i);
      v.outside = v.m !== m;
      cells.push(v);
    }
    return cells;
  }

  function maskTime(text) {
    var n = String(text || "").replace(/\D/g, "").slice(0, 4);
    return n.length > 2 ? n.slice(0, 2) + ":" + n.slice(2) : n;
  }

  // parseTime returns minutes after midnight, or null.
  function parseTime(text) {
    var s = String(text || "").trim(), m = /^(\d{1,2}):?(\d{2})$/.exec(s);
    if (!m) return null;
    var h = +m[1], min = +m[2];
    return h > 23 || min > 59 ? null : h * 60 + min;
  }

  function formatTime(min) { return pad(Math.floor(min / 60)) + ":" + pad(min % 60); }

  // stepTime moves to the next (dir 1) or previous (-1) multiple of step, wrapping around midnight.
  function stepTime(min, step, dir) {
    var next = dir > 0 ? Math.floor(min / step) * step + step : Math.ceil(min / step) * step - step;
    return ((next % 1440) + 1440) % 1440;
  }

  function timeList(step) { var out = []; for (var t = 0; t < 1440; t += step) out.push(t); return out; }

  // ---------- Masks ----------

  function onlyDigits(s) { return String(s || "").replace(/[^0-9]/g, ""); }
  function trimZeros(n) { var t = n.replace(/^0+/, ""); return t === "" && n !== "" ? "0" : t; }

  function maskNumber(s, places, group) {
    var i = s.indexOf(","), comma = i !== -1;
    var whole = comma ? s.slice(0, i) : s, frac = comma ? s.slice(i + 1) : "";
    var n = trimZeros(onlyDigits(whole)), dec = onlyDigits(frac).slice(0, places);
    if (comma && n === "") n = "0";
    if (group) n = n.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
    return comma ? n + "," + dec : n;
  }

  function maskCodes(s) {
    var up = String(s || "").toUpperCase(), codes = [], cur = "";
    for (var k = 0; k < up.length; k++) {
      var ch = up[k];
      if (ch >= "A" && ch <= "Z") {
        cur += ch;
        if (cur.length === 3) { codes.push(cur); cur = ""; }
      } else if (cur) { codes.push(cur); cur = ""; }
    }
    if (cur) codes.push(cur);
    var out = codes.join(", "), t = up.replace(/ +$/, "");
    if (out && t && !(t[t.length - 1] >= "A" && t[t.length - 1] <= "Z")) out += ", ";
    return out;
  }

  function mask(kind, s) {
    s = String(s == null ? "" : s);
    switch (kind) {
      case "money": return maskNumber(s, 2, true);
      case "decimal": return maskNumber(s.replace(".", ","), 4, false);
      case "integer": return trimZeros(onlyDigits(s));
      case "code3": return s.replace(/[^A-Za-z]/g, "").slice(0, 3).toUpperCase();
      case "codes": return maskCodes(s);
    }
    return s;
  }

  // settle cleans what typing leaves half-done when the field loses focus: "12.000," → "12.000", "GRU, " → "GRU".
  function settle(kind, s) {
    s = mask(kind, s);
    if (kind === "money" || kind === "decimal") return s.replace(/,$/, "");
    if (kind === "codes") return s.replace(/, $/, "");
    return s;
  }

  // typed says which characters the person typed (the rest the mask inserts): in numbers the decimal comma is typed,
  // in airport codes the ", " is inserted.
  function typed(kind) {
    if (kind === "decimal") return /[0-9,.]/; // "." becomes the decimal comma
    return kind === "money" ? /[0-9,]/ : /[0-9A-Za-z]/;
  }

  // caretAfter puts the caret after the same number of typed characters it had to its left before formatting.
  function caretAfter(kind, formatted, count) {
    if (count <= 0) return 0;
    for (var i = 0, seen = 0; i < formatted.length; i++) {
      if (typed(kind).test(formatted[i]) && ++seen === count) return i + 1;
    }
    return formatted.length;
  }

  var pure = { filterOptions: filterOptions, parseDate: parseDate, formatDate: formatDate, maskDate: maskDate, addDays: addDays,
    addMonths: addMonths, compareDates: compareDates, monthGrid: monthGrid, maskTime: maskTime, mask: mask, settle: settle,
    caretAfter: caretAfter, parseTime: parseTime, formatTime: formatTime, stepTime: stepTime, timeList: timeList };
  if (typeof module !== "undefined" && module.exports) { module.exports = pure; return; }

  var doc = root.document;
  var FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]):not(.select-native), select:not([disabled]):not(.select-native), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

  // ---------- Toast ----------

  function dismissNotice(el) {
    setTimeout(function () {
      el.classList.add("leaving");
      setTimeout(function () { el.remove(); }, 250);
    }, 4500);
  }

  // notify shows a floating notice; kind "error" for failures (the server's notices come from ui.Notify).
  function notify(text, kind) {
    var box = doc.getElementById("toasts");
    if (!box || !text) return;
    var el = doc.createElement("div");
    el.className = "toast" + (kind === "error" ? " toast-error" : "");
    if (kind === "error") el.setAttribute("role", "alert");
    el.innerHTML = icon(kind === "error" ? "x" : "check");
    var span = doc.createElement("span");
    span.textContent = text;
    el.appendChild(span);
    box.appendChild(el);
    dismissNotice(el);
  }

  // ---------- Modal ----------

  var modalTarget = function () { return doc.getElementById("modal"); };
  var opener = null;

  function focusables(el) {
    return Array.prototype.filter.call(el.querySelectorAll(FOCUSABLE), function (f) { return f.offsetParent !== null; });
  }

  function openModal(el) {
    doc.body.classList.add("has-modal");
    var initial = el.querySelector("[data-focus]") || el.querySelector(".modal-body " + FOCUSABLE) || el.querySelector(".modal-box");
    if (initial) initial.focus();
  }

  function closeModal() {
    var target = modalTarget();
    if (!target || !target.firstElementChild) return;
    target.innerHTML = "";
    doc.body.classList.remove("has-modal");
    if (opener && doc.contains(opener)) opener.focus();
    opener = null;
  }

  function openInModal(link) {
    if (!root.htmx) return false;
    opener = link;
    root.htmx.ajax("GET", link.getAttribute("href"), { target: "#modal", swap: "innerHTML" });
    return true;
  }

  // ---------- Select ----------

  // versioned sprite URL from <meta name="icons"> (the server puts the content hash in it)
  var iconsMeta = doc && doc.querySelector ? doc.querySelector('meta[name="icons"]') : null;
  var ICONS = (iconsMeta && iconsMeta.getAttribute("content")) || "/static/icons.svg";
  var icon = function (name) {
    return '<svg class="ic" aria-hidden="true" focusable="false"><use href="' + ICONS + '#i-' + name + '"></use></svg>';
  };
  var seq = 0;

  function initSelect(sel) {
    if (sel.dataset.cReady || sel.multiple) return;
    sel.dataset.cReady = "1";
    seq += 1;
    var id = "sel-" + seq;
    var options = Array.prototype.slice.call(sel.options);
    var withSearch = options.length > 8;

    var box = doc.createElement("div");
    box.className = "select";
    sel.parentNode.insertBefore(box, sel);
    box.appendChild(sel);
    sel.classList.add("select-native");
    sel.tabIndex = -1;
    sel.setAttribute("aria-hidden", "true");

    var button = doc.createElement("button");
    button.type = "button";
    button.className = "select-button";
    button.setAttribute("aria-haspopup", "listbox");
    button.setAttribute("aria-expanded", "false");
    button.setAttribute("aria-controls", id);
    if (sel.id) {
      var label = doc.querySelector('label[for="' + sel.id + '"]');
      if (label) { label.setAttribute("for", sel.id + "-button"); button.id = sel.id + "-button"; }
    }
    button.innerHTML = '<span class="label"></span>' + icon("chevron-down");
    box.appendChild(button);

    var panel = doc.createElement("div");
    panel.className = "select-panel";
    panel.hidden = true;
    var search = null;
    if (withSearch) {
      search = doc.createElement("input");
      search.type = "text";
      search.className = "select-search";
      search.placeholder = "Buscar…";
      search.setAttribute("aria-label", "Buscar opção");
      search.autocomplete = "off";
      panel.appendChild(search);
    }
    var list = doc.createElement("ul");
    list.className = "select-list";
    list.id = id;
    list.setAttribute("role", "listbox");
    panel.appendChild(list);
    box.appendChild(panel);

    var visible = [];
    var active = -1;

    function updateButton() {
      var o = sel.options[sel.selectedIndex];
      var span = button.querySelector(".label");
      span.textContent = o ? o.text : "";
      span.classList.toggle("is-placeholder", !o || o.value === "");
    }

    function render(term) {
      visible = filterOptions(options.map(function (o) { return o.text; }), term);
      list.innerHTML = "";
      if (!visible.length) {
        var empty = doc.createElement("li");
        empty.className = "select-empty";
        empty.textContent = "Nada encontrado";
        list.appendChild(empty);
      }
      visible.forEach(function (i, pos) {
        var li = doc.createElement("li");
        li.className = "select-option";
        li.id = id + "-" + i;
        li.setAttribute("role", "option");
        li.setAttribute("aria-selected", i === sel.selectedIndex ? "true" : "false");
        li.dataset.i = i;
        li.dataset.pos = pos;
        li.textContent = options[i].text;
        list.appendChild(li);
      });
      highlight(Math.max(0, visible.indexOf(sel.selectedIndex)));
    }

    function highlight(pos) {
      var items = list.querySelectorAll(".select-option");
      if (!items.length) { active = -1; return; }
      active = Math.max(0, Math.min(pos, items.length - 1));
      items.forEach(function (li, k) { li.classList.toggle("active", k === active); });
      var el = items[active];
      (search || button).setAttribute("aria-activedescendant", el.id);
      el.scrollIntoView({ block: "nearest" });
    }

    function open() {
      if (box.dataset.open !== undefined) return;
      closeAll(box);
      box.dataset.open = "";
      panel.hidden = false;
      button.setAttribute("aria-expanded", "true");
      if (search) { search.value = ""; }
      render("");
      if (search) search.focus();
    }

    function close(restoreFocus) {
      if (box.dataset.open === undefined) return;
      delete box.dataset.open;
      panel.hidden = true;
      button.setAttribute("aria-expanded", "false");
      if (restoreFocus) button.focus();
    }
    box._close = close;

    function choose(i) {
      if (i !== sel.selectedIndex) {
        sel.selectedIndex = i;
        sel.dispatchEvent(new Event("change", { bubbles: true }));
      }
      updateButton();
      close(true);
    }

    function onKeys(e) {
      var isOpen = box.dataset.open !== undefined;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (!isOpen) { open(); return; }
        highlight(active + (e.key === "ArrowDown" ? 1 : -1));
      } else if (e.key === "Enter" || (e.key === " " && e.target === button)) {
        e.preventDefault();
        if (!isOpen) { open(); return; }
        var el = list.querySelectorAll(".select-option")[active];
        if (el) choose(Number(el.dataset.i));
      } else if (e.key === "Escape" && isOpen) {
        e.preventDefault();
        e.stopPropagation();
        close(true);
      } else if (e.key === "Tab" && isOpen) {
        close(false);
      }
    }

    button.addEventListener("click", function () {
      if (box.dataset.open !== undefined) close(true); else open();
    });
    button.addEventListener("keydown", onKeys);
    if (search) {
      search.addEventListener("keydown", onKeys);
      search.addEventListener("input", function () { render(search.value); });
    }
    list.addEventListener("mousedown", function (e) { e.preventDefault(); });
    list.addEventListener("click", function (e) {
      var li = e.target.closest(".select-option");
      if (li) choose(Number(li.dataset.i));
    });
    list.addEventListener("mousemove", function (e) {
      var li = e.target.closest(".select-option");
      if (li && Number(li.dataset.pos) !== active) highlight(Number(li.dataset.pos));
    });
    sel.addEventListener("change", updateButton);
    if (sel.disabled) button.disabled = true;
    updateButton();
  }

  function closeAll(except) {
    doc.querySelectorAll(".select[data-open]").forEach(function (c) {
      if (c !== except && c._close) c._close(false);
    });
  }


  // ---------- Date picker: text field dd/mm/aaaa + calendar; pairs with data-range ----------

  var MONTHS = ["janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"];
  var WEEKDAYS = [["S", "segunda"], ["T", "terça"], ["Q", "quarta"], ["Q", "quinta"], ["S", "sexta"], ["S", "sábado"], ["D", "domingo"]];

  function todayDate() { var t = new Date(); return { y: t.getFullYear(), m: t.getMonth() + 1, d: t.getDate() }; }
  function same(a, b) { return !!a && !!b && compareDates(a, b) === 0; }

  function pairOf(input, role) {
    var name = input.dataset.range;
    if (!name) return null;
    var scope = input.form || doc;
    return scope.querySelector('input[data-range="' + name + '"][data-range-role="' + role + '"]');
  }

  function setValue(input, text) {
    input.value = text;
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function picker(input, kind, label) {
    var box = input.closest(".field-input") || input.parentNode;
    box.classList.add("picker");
    seq += 1;
    var panel = doc.createElement("div");
    panel.className = "picker-panel picker-" + kind;
    panel.id = kind + "-" + seq;
    panel.hidden = true;
    var button = doc.createElement("button");
    button.type = "button";
    button.className = "picker-toggle";
    button.setAttribute("aria-label", label);
    button.setAttribute("aria-haspopup", kind === "date" ? "dialog" : "listbox");
    button.setAttribute("aria-expanded", "false");
    button.setAttribute("aria-controls", panel.id);
    button.innerHTML = icon(kind === "date" ? "calendar" : "clock");
    box.appendChild(button);
    box.appendChild(panel);
    var api = {
      box: box, panel: panel, button: button,
      open: function () {
        closePickers(box);
        panel.hidden = false;
        box.dataset.open = "";
        button.setAttribute("aria-expanded", "true");
      },
      // place runs after the content is drawn: a panel that would cross the right edge aligns to the field's right.
      place: function () {
        panel.classList.remove("picker-right");
        if (panel.getBoundingClientRect().right > root.innerWidth - 8) panel.classList.add("picker-right");
        // inside a scrolling modal body the panel can fall below the fold: bring it into view
        if (panel.scrollIntoView) panel.scrollIntoView({ block: "nearest" });
      },
      close: function (focusInput) {
        if (panel.hidden) return;
        panel.hidden = true;
        delete box.dataset.open;
        button.setAttribute("aria-expanded", "false");
        if (focusInput) input.focus();
      }
    };
    box._close = api.close;
    // Wait for focus to settle: re-rendering the month replaces the focused button.
    box.addEventListener("focusout", function () {
      setTimeout(function () { if (!box.contains(doc.activeElement)) api.close(false); }, 0);
    });
    button.addEventListener("click", function () { panel.hidden ? api.onOpen() : api.close(true); });
    return api;
  }

  function closePickers(except) {
    doc.querySelectorAll(".picker[data-open]").forEach(function (b) { if (b !== except && b._close) b._close(false); });
  }

  function initDate(input) {
    if (input.dataset.cReady) return;
    input.dataset.cReady = "1";
    var p = picker(input, "date", "Abrir calendário");
    var view, focus;

    function min() {
      var start = input.dataset.rangeRole === "end" ? pairOf(input, "start") : null;
      return start ? parseDate(start.value) : null;
    }

    function render() {
      var chosen = parseDate(input.value), lo = min(), today = todayDate();
      var startEl = pairOf(input, "start"), endEl = pairOf(input, "end");
      var rs = startEl && parseDate(startEl.value), re = endEl && parseDate(endEl.value);
      var html = '<div class="cal-head"><button type="button" class="btn-icon" data-cal="prev" aria-label="Mês anterior">' + icon("chevron-left") +
        '</button><p class="cal-title" aria-live="polite">' + MONTHS[view.m - 1] + " de " + view.y +
        '</p><button type="button" class="btn-icon" data-cal="next" aria-label="Próximo mês">' + icon("chevron-right") + "</button></div>" +
        '<table class="cal" role="grid" aria-label="' + MONTHS[view.m - 1] + " de " + view.y + '"><thead><tr>';
      WEEKDAYS.forEach(function (w) { html += '<th scope="col" abbr="' + w[1] + '">' + w[0] + "</th>"; });
      html += "</tr></thead><tbody>";
      monthGrid(view.y, view.m).forEach(function (c, i) {
        if (i % 7 === 0) html += "<tr>";
        var cls = ["cal-day"];
        if (c.outside) cls.push("outside");
        if (same(c, today)) cls.push("today");
        if (same(c, chosen)) cls.push("selected");
        if (rs && re && compareDates(c, rs) >= 0 && compareDates(c, re) <= 0) cls.push("in-range");
        if (same(c, rs)) cls.push("range-start");
        if (same(c, re)) cls.push("range-end");
        var off = lo && compareDates(c, lo) < 0;
        html += '<td role="gridcell"' + (same(c, chosen) ? ' aria-selected="true"' : "") + '><button type="button" class="' + cls.join(" ") + '" data-date="' + formatDate(c) + '"' +
          ' tabindex="' + (same(c, focus) ? "0" : "-1") + '"' + (off ? " disabled" : "") +
          ' aria-label="' + c.d + " de " + MONTHS[c.m - 1] + " de " + c.y + '">' + c.d + "</button></td>";
        if (i % 7 === 6) html += "</tr>";
      });
      html += '</tbody></table><div class="cal-foot"><button type="button" class="btn btn-small" data-cal="today">Hoje</button>' +
        '<button type="button" class="btn btn-small btn-ghost" data-cal="clear">Limpar</button></div>';
      p.panel.innerHTML = html;
    }

    function focusDay(v) {
      var lo = min();
      if (lo && compareDates(v, lo) < 0) v = lo;
      focus = v;
      if (v.y !== view.y || v.m !== view.m) view = { y: v.y, m: v.m, d: 1 };
      render();
      var b = p.panel.querySelector('[data-date="' + formatDate(v) + '"]');
      if (b) b.focus();
    }

    function choose(v) {
      setValue(input, formatDate(v));
      p.close(true);
      // Picking the start of a window opens the end, starting on the same month.
      var end = input.dataset.rangeRole === "start" && pairOf(input, "end");
      if (end) {
        var e = parseDate(end.value);
        if (e && compareDates(e, v) < 0) setValue(end, "");
        if (!e || compareDates(e, v) < 0) {
          var api = end.closest(".picker");
          if (api && api._openAt) api._openAt(v);
        }
      }
    }

    p.onOpen = function (at) {
      focus = at || parseDate(input.value) || min() || todayDate();
      view = { y: focus.y, m: focus.m, d: 1 };
      p.open();
      focusDay(focus);
      p.place();
    };
    p.box._openAt = function (v) { p.onOpen(v); };

    p.panel.addEventListener("click", function (e) {
      var b = e.target.closest("button");
      if (!b || b.disabled) return;
      if (b.dataset.date) return choose(parseDate(b.dataset.date));
      if (b.dataset.cal === "prev") focusDay(addMonths(focus, -1));
      if (b.dataset.cal === "next") focusDay(addMonths(focus, 1));
      if (b.dataset.cal === "today") choose(todayDate());
      if (b.dataset.cal === "clear") { setValue(input, ""); p.close(true); }
    });

    p.panel.addEventListener("keydown", function (e) {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); p.close(true); return; }
      if (!e.target.dataset || !e.target.dataset.date) return;
      var moves = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 };
      if (moves[e.key] !== undefined) { e.preventDefault(); focusDay(addDays(focus, moves[e.key])); return; }
      if (e.key === "PageUp" || e.key === "PageDown") {
        e.preventDefault();
        var n = (e.key === "PageUp" ? -1 : 1) * (e.shiftKey ? 12 : 1);
        focusDay(addMonths(focus, n));
        return;
      }
      if (e.key === "Home" || e.key === "End") {
        e.preventDefault();
        var wd = (new Date(Date.UTC(focus.y, focus.m - 1, focus.d)).getUTCDay() + 6) % 7;
        focusDay(addDays(focus, e.key === "Home" ? -wd : 6 - wd));
      }
    });

    input.addEventListener("input", function (e) {
      if (!e.isTrusted) return;
      var atEnd = input.selectionStart === input.value.length;
      if (atEnd) input.value = maskDate(input.value);
    });
    input.addEventListener("blur", function () {
      var v = parseDate(input.value);
      if (v && formatDate(v) !== input.value) setValue(input, formatDate(v));
    });
    input.addEventListener("keydown", function (e) {
      if (e.key === "ArrowDown" && (e.altKey || !input.value)) { e.preventDefault(); p.onOpen(); }
    });
  }

  // ---------- Time picker: hh:mm typed, ↑ ↓ step (data-step minutes), list of times ----------

  function initTime(input) {
    if (input.dataset.cReady) return;
    input.dataset.cReady = "1";
    var step = +input.dataset.step || 15;
    var p = picker(input, "time", "Escolher horário");
    var list = doc.createElement("ul");
    list.className = "select-list";
    list.setAttribute("role", "listbox");
    list.setAttribute("aria-label", "Horários");
    p.panel.appendChild(list);
    timeList(step).forEach(function (t) {
      var li = doc.createElement("li");
      li.className = "select-option";
      li.setAttribute("role", "option");
      li.tabIndex = -1;
      li.dataset.time = formatTime(t);
      li.textContent = formatTime(t);
      list.appendChild(li);
    });

    function pick(text) { setValue(input, text); p.close(true); }

    p.onOpen = function () {
      p.open();
      p.place();
      var now = parseTime(input.value);
      var target = formatTime(now === null ? 8 * 60 : Math.round(now / step) * step % 1440);
      list.querySelectorAll(".select-option").forEach(function (li) { li.setAttribute("aria-selected", li.dataset.time === input.value ? "true" : "false"); });
      var li = list.querySelector('[data-time="' + target + '"]');
      if (li) { list.scrollTop = li.offsetTop - list.clientHeight / 2; li.focus(); }
    };

    list.addEventListener("click", function (e) { var li = e.target.closest("[data-time]"); if (li) pick(li.dataset.time); });
    list.addEventListener("keydown", function (e) {
      var li = e.target.closest("[data-time]");
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); p.close(true); return; }
      if (!li) return;
      if (e.key === "Enter" || e.key === " ") { e.preventDefault(); pick(li.dataset.time); return; }
      var to = e.key === "ArrowDown" ? li.nextElementSibling : e.key === "ArrowUp" ? li.previousElementSibling : null;
      if (to) { e.preventDefault(); to.focus(); }
    });

    input.addEventListener("input", function (e) {
      if (e.isTrusted && input.selectionStart === input.value.length) input.value = maskTime(input.value);
    });
    input.addEventListener("blur", function () {
      var t = parseTime(input.value);
      if (t !== null && formatTime(t) !== input.value) setValue(input, formatTime(t));
    });
    input.addEventListener("keydown", function (e) {
      if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
      if (e.altKey) { e.preventDefault(); p.onOpen(); return; }
      e.preventDefault();
      var t = parseTime(input.value);
      setValue(input, formatTime(t === null ? 8 * 60 : stepTime(t, step, e.key === "ArrowUp" ? 1 : -1)));
    });
  }

  // ---------- Registry ----------

  // ---------- Masks on typing (data-mask) ----------

  function initMask(input) {
    if (input.dataset.cReady) return;
    input.dataset.cReady = "1";
    var kind = input.dataset.mask;
    input.addEventListener("input", function (e) {
      if (e.isComposing) return;
      var v = input.value, at = input.selectionStart == null ? v.length : input.selectionStart;
      var left = v.slice(0, at).split("").filter(function (ch) { return typed(kind).test(ch); }).length;
      var out = mask(kind, v);
      if (out === v) return;
      input.value = out;
      if (doc.activeElement === input) {
        // typing at the end stays at the end, past any separator the mask added
        var pos = at >= v.length ? out.length : caretAfter(kind, out, left);
        input.setSelectionRange(pos, pos);
      }
    });
    input.addEventListener("blur", function () {
      var out = settle(kind, input.value);
      if (out !== input.value) setValue(input, out);
    });
  }

  function init(scope) {
    scope.querySelectorAll("select").forEach(initSelect);
    scope.querySelectorAll('input[data-c="date"]').forEach(initDate);
    scope.querySelectorAll('input[data-c="time"]').forEach(initTime);
    scope.querySelectorAll("input[data-mask]").forEach(initMask);
    scope.querySelectorAll('[data-c="notice"]:not([data-c-ready])').forEach(function (el) {
      el.dataset.cReady = "1";
      dismissNotice(el);
    });
  }

  doc.addEventListener("DOMContentLoaded", function () { init(doc); });

  // A request htmx does not swap (server error, no connection) would otherwise end in silence.
  doc.addEventListener("htmx:responseError", function () { notify("Não deu certo agora. Tente de novo.", "error"); });
  doc.addEventListener("htmx:sendError", function () { notify("Sem conexão. Confira a internet e tente de novo.", "error"); });

  // htmx:load fires for every new piece of content, including outerHTML swaps (tables), where afterSwap's target is the old node.
  doc.addEventListener("htmx:load", function (e) { if (e.detail && e.detail.elt) init(e.detail.elt); });

  doc.addEventListener("htmx:afterSwap", function (e) {
    var target = e.detail && e.detail.target;
    if (!target) return;
    init(target);
    if (target.id === "modal" && target.firstElementChild) openModal(target);
  });


  doc.addEventListener("click", function (e) {
    if (!e.target.closest(".select")) closeAll(null);

    var link = e.target.closest("a[data-modal]");
    if (link && !e.metaKey && !e.ctrlKey && !e.shiftKey && e.button === 0) {
      if (openInModal(link)) e.preventDefault();
      return;
    }

    var close = e.target.closest('[data-action="close-modal"]');
    if (close && close.closest("#modal")) {
      var modal = close.closest(".modal");
      if (close.classList.contains("modal-backdrop") && modal && modal.hasAttribute("data-fixed")) return;
      e.preventDefault();
      closeModal();
      return;
    }
  });

  doc.addEventListener("keydown", function (e) {
    var target = modalTarget();
    if (!target || !target.firstElementChild) return;
    if (e.key === "Escape") {
      if (e.target.closest && e.target.closest(".select[data-open], .picker[data-open]")) return;
      e.preventDefault();
      closeModal();
      return;
    }
    if (e.key === "Tab") {
      var f = focusables(target);
      if (!f.length) return;
      var first = f[0], last = f[f.length - 1];
      if (e.shiftKey && (doc.activeElement === first || !target.contains(doc.activeElement))) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && (doc.activeElement === last || !target.contains(doc.activeElement))) { e.preventDefault(); first.focus(); }
    }
  });

  root.components = { notify: notify, closeModal: closeModal };
})(typeof window !== "undefined" ? window : globalThis);
