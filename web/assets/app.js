/* Agri E-Way Bill Exemption Checker: the local interface.
 *
 * Every rule lives in the Go package behind /api. This file collects the
 * answers and draws what comes back; it decides nothing itself. Everything is
 * built with createElement and textContent, never innerHTML, so whatever a
 * user typed goes into the page as text. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function opt(value, label) { var o = el("option", null, label); o.value = value; return o; }

  function flash(msg, level, box) {
    box = box || byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }

  function api(method, path, body) {
    var o = { method: method, headers: {} };
    if (body !== undefined) { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return fetch(path, o).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      }, function () { throw new Error("the tool returned " + res.status + " and no readable answer"); });
    });
  }

  // Money comes back from Go as integer paise; this only formats it.
  function rs(paise) {
    var neg = paise < 0; if (neg) paise = -paise;
    var whole = Math.floor(paise / 100), p = paise % 100;
    var s = String(whole), last3 = s.slice(-3), rest = s.slice(0, -3);
    if (rest) last3 = rest.replace(/\B(?=(\d{2})+(?!\d))/g, ",") + "," + last3;
    return (neg ? "-" : "") + "₹" + last3 + "." + (p < 10 ? "0" : "") + p;
  }
  function matchKey(s) { return String(s || "").toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); }

  var state = null;
  var lastMovement = null; // the movement the verdict on screen was decided for

  /* ---------- tabs ---------- */
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name)); });
    ["check", "saved", "list", "settings"].forEach(function (p) { byId("panel-" + p).hidden = p !== name; });
    flash("");
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- state ---------- */
  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      fillStates();
      renderEntries();
      renderSaved();
      renderSettings();
      document.querySelectorAll("select.entry-select").forEach(function (sel) { refillEntrySelect(sel); });
    }).catch(fail);
  }

  function entryByKey(key) {
    if (!state) return null;
    for (var i = 0; i < state.entries.length; i++) if (state.entries[i].key === key) return state.entries[i];
    return null;
  }

  function fillStates() {
    ["m-from", "m-to", "l-state"].forEach(function (id) {
      var sel = byId(id), was = sel.value;
      clear(sel);
      sel.appendChild(opt("", "Choose a State"));
      state.states.forEach(function (st) { sel.appendChild(opt(String(st.code), st.name + " (" + String(st.code).padStart(2, "0") + ")")); });
      sel.value = was;
    });
  }

  /* ---------- the goods lines ---------- */
  var ANSWERS = [["", "Not answered"], ["yes", "Yes"], ["no", "No"], ["unsure", "Not sure"]];
  var RATES = [["0", "0% (exempt or nil)"], ["5", "5%"], ["18", "18%"], ["40", "40%"], ["3", "3%"], ["1.5", "1.5%"], ["0.25", "0.25%"], ["12", "12% (only for listed goods after 22 Sep 2025)"], ["28", "28% (only for listed goods after 22 Sep 2025)"]];
  var lineSeq = 0;

  function selectOf(id, pairs, value) {
    var s = el("select"); s.id = id;
    pairs.forEach(function (p) { s.appendChild(opt(p[0], p[1])); });
    if (value !== undefined) s.value = value;
    return s;
  }
  function field(labelText, control, hint) {
    var f = el("div", "field"), l = el("label", null, labelText);
    l.htmlFor = control.id;
    if (hint) { l.appendChild(document.createTextNode(" ")); l.appendChild(el("span", "hint", hint)); }
    f.appendChild(l); f.appendChild(control);
    return f;
  }
  function input(id, type, placeholder, mode) {
    var i = el("input"); i.id = id; i.type = type || "text";
    if (placeholder) i.placeholder = placeholder;
    if (mode) i.inputMode = mode;
    return i;
  }

  function refillEntrySelect(sel, filter) {
    var was = sel.value, q = matchKey(filter);
    clear(sel);
    sel.appendChild(opt("", "Not in this list / I cannot find it"));
    if (!state) return;
    state.entries.forEach(function (e) {
      var label = "S.No. " + e.serial + " · " + e.hsn + " · " + e.text;
      if (label.length > 110) label = label.slice(0, 107) + "...";
      if (q && matchKey(e.text + e.hsn + "sno" + e.serial).indexOf(q) < 0 && e.key !== was) return;
      sel.appendChild(opt(e.key, label));
    });
    sel.value = was;
  }

  function addLine() {
    var n = ++lineSeq, id = function (k) { return "l" + n + "-" + k; };
    var fs = el("fieldset", "line"); fs.setAttribute("data-line", String(n));
    fs.appendChild(el("legend", null, "Goods line"));

    var find = input(id("find"), "text", "type to narrow the list, e.g. wheat or 1001");
    var sel = el("select", "entry-select"); sel.id = id("entry");
    refillEntrySelect(sel);
    find.addEventListener("input", function () { refillEntrySelect(sel, find.value); });
    fs.appendChild(field("Find the goods in the exemption list", find));
    fs.appendChild(field("Exemption list entry", sel));

    var quote = el("div", "quote"); quote.hidden = true; fs.appendChild(quote);

    var goods = input(id("goods"), "text", "as written on your invoice, e.g. Paddy (raw), 50 kg sacks");
    fs.appendChild(field("Goods", goods));
    var suggest = el("div", "suggest"); suggest.hidden = true; fs.appendChild(suggest);

    var matches = selectOf(id("matches"), ANSWERS);
    var matchesF = field("Do the goods, as they are now, fit the entry's words exactly?", matches, "fresh or dried, raw or processed, of seed quality: whatever the words say");
    fs.appendChild(matchesF);

    var pre = selectOf(id("pre"), ANSWERS);
    var preF = field("Pre-packed for retail sale, in packs that must carry Legal Metrology declarations?", pre, "the test is the pack, not the brand");
    fs.appendChild(preF);
    var packWrap = el("div", "row2");
    var packQty = input(id("packqty"), "text", "e.g. 25", "decimal");
    var packUnit = selectOf(id("packunit"), [["", "Choose"], ["kg", "kg"], ["l", "litres"]]);
    packWrap.appendChild(field("Net quantity in one pack", packQty));
    packWrap.appendChild(field("Unit", packUnit));
    fs.appendChild(packWrap);

    var cake = selectOf(id("cake"), ANSWERS);
    var cakeF = field("Is this line de-oiled cake?", cake, "Rule 138(14)(e) does not excuse de-oiled cake");
    fs.appendChild(cakeF);

    var r1 = el("div", "row3");
    var hsn = input(id("hsn"), "text", "4, 6 or 8 digits", "numeric");
    var qty = input(id("qty"), "text", "e.g. 120", "decimal");
    var unit = el("select"); unit.id = id("unit");
    unit.appendChild(opt("", "Choose"));
    (state ? state.units : []).forEach(function (u) { unit.appendChild(opt(u, u)); });
    r1.appendChild(field("HSN", hsn, "for the e-way bill"));
    r1.appendChild(field("Quantity", qty));
    r1.appendChild(field("Unit (UQC)", unit));
    fs.appendChild(r1);

    var r2 = el("div", "row3");
    var taxable = input(id("taxable"), "text", "e.g. 48000", "decimal");
    var rate = selectOf(id("rate"), RATES);
    var cess = input(id("cess"), "text", "0", "decimal");
    r2.appendChild(field("Taxable value, ₹", taxable, "before GST"));
    r2.appendChild(field("GST rate", rate));
    r2.appendChild(field("Cess, ₹", cess, "if any"));
    fs.appendChild(r2);
    var oldWrap = el("div", "field"), oldL = el("label", "check"), old = el("input");
    old.type = "checkbox"; old.id = id("old");
    oldL.appendChild(old); oldL.appendChild(document.createTextNode(" I have checked this HSN still carries this rate on the movement date"));
    oldWrap.appendChild(oldL); fs.appendChild(oldWrap);

    var rm = el("button", "rm", "Remove this line"); rm.type = "button";
    rm.addEventListener("click", function () { fs.remove(); numberLines(); invalidate(); });
    fs.appendChild(rm);

    function sync() {
      var e = entryByKey(sel.value);
      clear(quote);
      quote.hidden = !e;
      if (e) {
        var head = el("div");
        head.appendChild(el("strong", null, "Notification " + e.notification + ", S.No. " + e.serial + " (" + e.hsn + "): "));
        head.appendChild(document.createTextNode(e.text));
        quote.appendChild(head);
        var chip = el("span", e.confirmed ? "chip green" : "chip amber", e.confirmed ? "Confirmed " + e.confirmedOn : "Unconfirmed: cannot clear a movement until you confirm it");
        quote.appendChild(chip);
        quote.appendChild(el("span", "src", "In force " + e.from + (e.to ? " to " + e.to : " onwards") + ". Source: " + e.source));
      }
      matchesF.hidden = !e;
      preF.hidden = !(e && e.prepackTest);
      packWrap.hidden = !(e && e.prepackTest && pre.value === "yes");
      cakeF.hidden = !(e && e.deoiledCake === "ask");
      oldWrap.hidden = !(rate.value === "12" || rate.value === "28");
    }
    // A new entry makes the old answers meaningless: clear them (they were about other words).
    sel.addEventListener("change", function () {
      matches.value = ""; pre.value = ""; packQty.value = ""; packUnit.value = ""; cake.value = "";
      var e = entryByKey(sel.value);
      hsn.value = e && /^\d{4}(\d{2}){0,2}$/.test(e.hsn.replace(/ /g, "")) ? e.hsn.replace(/ /g, "") : "";
      suggest.hidden = true;
      sync();
    });
    pre.addEventListener("change", function () { if (pre.value !== "yes") { packQty.value = ""; packUnit.value = ""; } sync(); });
    rate.addEventListener("change", function () { old.checked = false; sync(); });
    goods.addEventListener("change", function () { suggestFor(goods.value, sel, suggest); });
    fs.addEventListener("input", invalidate);
    fs.addEventListener("change", invalidate);
    sync();

    fs._read = function () {
      return {
        entryKey: sel.value, goods: goods.value, hsn: hsn.value.trim(),
        matches: matchesF.hidden ? "" : matches.value,
        prepacked: preF.hidden ? "" : pre.value,
        packQty: packWrap.hidden ? "" : packQty.value, packUnit: packWrap.hidden ? "" : packUnit.value,
        deoiledCake: cakeF.hidden ? "" : cake.value,
        qty: qty.value.trim(), unit: unit.value,
        taxableRs: taxable.value, ratePct: rate.value, cessRs: cess.value,
        oldSlabChecked: !oldWrap.hidden && old.checked
      };
    };
    byId("lines").appendChild(fs);
    numberLines();
    return fs;
  }

  // Look-alikes: when the goods are typed but no entry is picked, offer
  // entries whose words contain a word of what was typed.
  function suggestFor(text, sel, box) {
    clear(box); box.hidden = true;
    if (sel.value || !state) return;
    var words = String(text).toLowerCase().split(/[^\p{L}]+/u).filter(function (w) { return w.length >= 4; });
    if (!words.length) return;
    var hits = state.entries.filter(function (e) {
      var k = matchKey(e.text);
      return words.some(function (w) { return k.indexOf(matchKey(w)) >= 0; });
    }).slice(0, 4);
    if (!hits.length) return;
    box.appendChild(el("span", null, "Entries with these words:"));
    hits.forEach(function (e) {
      var b = el("button", null, "S.No. " + e.serial + ": " + e.text.slice(0, 48) + (e.text.length > 48 ? "..." : ""));
      b.type = "button";
      b.addEventListener("click", function () { sel.value = e.key; sel.dispatchEvent(new Event("change")); });
      box.appendChild(b);
    });
    box.hidden = false;
  }

  function numberLines() {
    document.querySelectorAll("#lines fieldset.line").forEach(function (fs, i) {
      fs.querySelector("legend").textContent = "Line " + (i + 1);
    });
  }

  function readMovement() {
    return {
      date: byId("m-date").value,
      fromState: Number(byId("m-from").value) || 0,
      toState: Number(byId("m-to").value) || 0,
      mode: byId("m-mode").value,
      purpose: byId("m-purpose").value,
      weighbridge: byId("m-weigh").checked,
      // Whole km only: 20.5 km must not be cut to 20 and pass clause (n); anything else goes as 0 and is refused.
      weighbridgeKm: byId("m-weigh").checked && /^\d+$/.test(byId("m-weigh-km").value.trim()) ? Number(byId("m-weigh-km").value) : 0,
      notifiedArea: byId("m-area").value,
      lines: Array.prototype.map.call(document.querySelectorAll("#lines fieldset.line"), function (fs) { return fs._read(); })
    };
  }

  // Any change after a check makes the verdict on screen stale.
  function invalidate() {
    if (!lastMovement) return;
    lastMovement = null;
    byId("do-save").disabled = true;
    var v = byId("verdict");
    if (!v.hidden) {
      clear(v);
      v.appendChild(el("p", "empty", "You changed an answer. Press Check again for an answer to what is on the form now."));
    }
  }

  function newCheck() {
    clear(byId("lines"));
    lineSeq = 0;
    ["m-ref", "m-weigh-km"].forEach(function (i) { byId(i).value = ""; });
    byId("m-from").value = ""; byId("m-to").value = "";
    byId("m-mode").value = "road"; byId("m-purpose").value = "supply"; byId("m-area").value = "";
    byId("m-weigh").checked = false; byId("m-weigh-km-wrap").hidden = true;
    // "Today" is taken now, at the moment of entry, from the tool's clock in India time.
    api("GET", "/api/state").then(function (s) { byId("m-date").value = s.today; }).catch(fail);
    addLine();
    lastMovement = null;
    byId("do-save").disabled = true;
    byId("verdict").hidden = true;
  }

  byId("m-weigh").addEventListener("change", function () {
    byId("m-weigh-km-wrap").hidden = !byId("m-weigh").checked;
    if (!byId("m-weigh").checked) byId("m-weigh-km").value = "";
  });
  ["m-date", "m-from", "m-to", "m-mode", "m-purpose", "m-weigh", "m-weigh-km", "m-area"].forEach(function (i) {
    byId(i).addEventListener("change", invalidate);
    byId(i).addEventListener("input", invalidate);
  });
  byId("add-line").addEventListener("click", function () { addLine(); invalidate(); });
  byId("do-new").addEventListener("click", function () { flash(""); newCheck(); });
  byId("do-check").addEventListener("click", function () {
    var m = readMovement();
    api("POST", "/api/decide", m).then(function (v) {
      flash("");
      lastMovement = m;
      byId("do-save").disabled = false;
      var box = byId("verdict");
      clear(box); box.hidden = false;
      renderVerdict(box, v, null);
      box.scrollIntoView({ behavior: "smooth", block: "start" });
    }).catch(fail);
  });
  byId("do-save").addEventListener("click", function () {
    if (!lastMovement) return;
    api("POST", "/api/checks", { ref: byId("m-ref").value, movement: lastMovement }).then(function (c) {
      flash("Saved as check " + c.id + ".", "ok");
      return load().then(function () { showTab("saved"); openSaved(c.id); flash("Saved as check " + c.id + ".", "ok"); });
    }).catch(fail);
  });

  /* ---------- the verdict ---------- */
  var OUTCOME = { needed: "E-way bill needed", not_needed: "No e-way bill needed", treat_as_needed: "Treat as needed" };
  var STATUS = { exempt: ["green", "Exempt"], taxable: ["red", "Taxable"], open: ["amber", "Not settled"] };

  function list(items, cls) {
    var ul = el("ul", cls);
    items.forEach(function (t) { ul.appendChild(el("li", null, t)); });
    return ul;
  }

  function renderVerdict(box, v, saved) {
    var b = el("div", "banner " + v.outcome);
    b.appendChild(el("div", "k", OUTCOME[v.outcome] || v.outcome));
    b.appendChild(el("div", "h", v.headline));
    var unconfirmed = v.lines.some(function (r) { return r.entry && !r.entry.confirmed; });
    if (unconfirmed) b.appendChild(el("span", "draft", "DRAFT: rests on exemption entries you have not confirmed"));
    box.appendChild(b);
    if (saved) box.appendChild(el("p", "hint", "Check " + saved.id + (saved.ref ? " (" + saved.ref + ")" : "") + ", saved " + saved.recordedAt.replace("T", " ").slice(0, 16) + " India time, for a movement on " + v.date + "."));

    box.appendChild(el("h3", null, "The rule it rests on"));
    box.appendChild(list(v.basis));
    if (v.carry) box.appendChild(el("p", "carry", v.carry));

    var sums = el("div", "sums");
    [[rs(v.value), "Consignment value tested" + (v.open.length ? " (open lines counted as taxable)" : "")],
     [rs(v.excludedExempt), "Exempt goods left out of the value"],
     [rs(v.threshold), "Limit: a bill is needed above this"]].forEach(function (p) {
      var c = el("div", "c"); c.appendChild(el("div", "n", p[0])); c.appendChild(el("div", "l", p[1])); sums.appendChild(c);
    });
    box.appendChild(sums);
    box.appendChild(el("p", "hint", "Limit used: " + v.thresholdBasis + ". Tax is worked line by line, each CGST, SGST or IGST amount rounded half up to the paisa; check it against your invoice if the value is close to the limit."));

    if (v.why.length) { box.appendChild(el("h3", null, "How it got there")); box.appendChild(list(v.why)); }
    if (v.open.length) { box.appendChild(el("h3", null, "Settle these and the answer may change")); box.appendChild(list(v.open, "caveats")); }
    if (v.caveats.length) { box.appendChild(el("h3", null, "What this answer could not check")); box.appendChild(list(v.caveats, "caveats")); }

    box.appendChild(el("h3", null, "Line by line"));
    var rows = el("div", "rows");
    v.lines.forEach(function (r) {
      var c = el("div", "rowcard"), top = el("div", "top");
      top.appendChild(el("span", "t", "Line " + r.n + ": " + (r.goods || (r.entry ? "S.No. " + r.entry.serial : "goods"))));
      var st = STATUS[r.status] || ["", r.status];
      var chip = el("span", "chip " + st[0], st[1] + (r.status === "exempt" ? (r.covered ? ", excused by 138(14)(e)" : ", not excused") : ""));
      top.appendChild(chip);
      c.appendChild(top);
      var money = el("div", "meta money", "Taxable " + rs(r.taxable) + " + tax " + rs(r.cgst + r.sgst + r.igst) + " + cess " + rs(r.cess) + " = " + rs(r.value) + (r.counted ? "  · counted" : "  · left out"));
      c.appendChild(money);
      if (r.entry) c.appendChild(el("div", "meta", "Read against Notification " + r.entry.notification + ", S.No. " + r.entry.serial + " (" + r.entry.hsn + "), version " + r.entry.version + (r.entry.confirmed ? ", confirmed" : ", unconfirmed")));
      var ul = el("ul");
      r.reasons.forEach(function (t) { ul.appendChild(el("li", null, t)); });
      r.warnings.forEach(function (t) { ul.appendChild(el("li", "warn", t)); });
      c.appendChild(ul);
      rows.appendChild(c);
    });
    box.appendChild(rows);
  }

  /* ---------- saved checks ---------- */
  function renderSaved() {
    var box = byId("saved-list");
    clear(box);
    if (!state.checks.length) { box.appendChild(el("p", "empty", "No saved checks yet. Check a movement and press Save this check.")); return; }
    var rows = el("div", "rows");
    state.checks.forEach(function (c) {
      var card = el("div", "rowcard"), top = el("div", "top");
      top.appendChild(el("span", "t", "Check " + c.id + (c.ref ? ": " + c.ref : "")));
      var cls = { needed: "red", not_needed: "green", treat_as_needed: "amber" }[c.verdict.outcome];
      top.appendChild(el("span", "chip " + cls, OUTCOME[c.verdict.outcome]));
      card.appendChild(top);
      card.appendChild(el("div", "meta", "Movement on " + c.movement.date + " · saved " + c.recordedAt.replace("T", " ").slice(0, 16) + " · " + c.verdict.headline));
      var ewb = c.events.filter(function (e) { return e.kind === "ewb_recorded"; }).pop();
      var prep = c.events.some(function (e) { return e.kind === "prepared"; });
      card.appendChild(el("div", "meta", ewb ? "E-way bill number recorded by you: " + ewb.ewbNo : prep ? "Request prepared (not sent). No e-way bill number recorded yet." : "No e-way bill request prepared."));
      var acts = el("div", "acts"), open = el("button", null, "Open");
      open.type = "button";
      open.addEventListener("click", function () { openSaved(c.id); });
      acts.appendChild(open); card.appendChild(acts);
      rows.appendChild(card);
    });
    box.appendChild(rows);
  }

  function savedByID(id) {
    for (var i = 0; i < state.checks.length; i++) if (state.checks[i].id === id) return state.checks[i];
    return null;
  }

  function openSaved(id) {
    var c = savedByID(id), box = byId("saved-detail");
    if (!c) return;
    clear(box); box.hidden = false;
    var h = el("h2", null, "Check " + c.id); box.appendChild(h);
    var acts = el("div", "btnrow"), pr = el("button", "btn ghost", "Print this check");
    pr.type = "button"; pr.addEventListener("click", function () { window.print(); });
    acts.appendChild(pr); box.appendChild(acts);
    var vbox = el("div", "verdict-card"); renderVerdict(vbox, c.verdict, c); box.appendChild(vbox);

    box.appendChild(el("h3", "sub", "History"));
    box.appendChild(list(["Saved " + c.recordedAt.replace("T", " ").slice(0, 16)].concat(c.events.map(function (e) {
      return e.at.replace("T", " ").slice(0, 16) + ": " + (e.kind === "prepared" ? "request body prepared (nothing was sent)" : "e-way bill number " + e.ewbNo + " typed in by you");
    }))));

    renderPrepare(box, c);
    box.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function renderPrepare(box, c) {
    box.appendChild(el("h3", "sub", "Prepare the e-way bill request"));
    box.appendChild(el("div", "note", "This tool never contacts the e-way bill system. It prepares the request body for a \"generate\" call to the NIC e-way bill API, laid out as this tool's own reading of the published API fields (not checked against the current NIC schema). Submit it through your GSP or registered API client, or type the same details into the portal yourself. Only Regular transactions are handled; bill-to/ship-to is not."));
    var f = el("form"); f.noValidate = true;
    var pid = function (k) { return "pa" + c.id + "-" + k; };
    function sel(k, pairs, value) { var s = selectOf(pid(k), pairs, value); return s; }
    var subs = Object.keys(state.subSupply).map(function (k) { return [k, state.subSupply[k]]; });
    var docs = Object.keys(state.docTypes).map(function (k) { return [k, state.docTypes[k] + " (" + k + ")"]; });
    var allExempt = c.verdict.lines.every(function (r) { return r.status === "exempt"; });
    var g = {
      supplyType: sel("st", [["O", "Outward (you are sending)"], ["I", "Inward (you are receiving)"]], "O"),
      subSupplyType: sel("sst", subs, c.movement.purpose === "jobwork" ? "4" : "1"),
      subSupplyDesc: input(pid("ssd"), "text", "only for Others"),
      docType: sel("dt", docs, allExempt ? "BIL" : "INV"),
      docNo: input(pid("dn"), "text", "e.g. FPO/24-25/118"),
      docDate: input(pid("dd"), "date"),
      fromGstin: input(pid("fg"), "text", "15 characters, or URP"), fromName: input(pid("fn"), "text"),
      fromAddr1: input(pid("fa"), "text"), fromPlace: input(pid("fp"), "text"), fromPin: input(pid("fpin"), "text", "6 digits", "numeric"),
      toGstin: input(pid("tg"), "text", "15 characters, or URP"), toName: input(pid("tn"), "text"),
      toAddr1: input(pid("ta"), "text"), toPlace: input(pid("tp"), "text"), toPin: input(pid("tpin"), "text", "6 digits", "numeric"),
      distanceKm: input(pid("km"), "number", "approximate road distance"),
      vehicleNo: input(pid("veh"), "text", "e.g. KA11AB1234 (Part B)"),
      transporterId: input(pid("tid"), "text", "optional"), transporterName: input(pid("tnm"), "text", "optional"),
      transDocNo: input(pid("tdn"), "text", "optional"), transDocDate: input(pid("tdd"), "date")
    };
    function row(a, b) { var r = el("div", "row2"); r.appendChild(a); r.appendChild(b); f.appendChild(r); }
    row(field("Supply type", g.supplyType), field("Sub-supply type", g.subSupplyType));
    row(field("Sub-supply description", g.subSupplyDesc), field("Document type", g.docType, allExempt ? "all lines exempt: usually a bill of supply" : ""));
    row(field("Document number", g.docNo), field("Document date", g.docDate));
    row(field("From GSTIN", g.fromGstin), field("From name", g.fromName));
    row(field("From address", g.fromAddr1), field("From place", g.fromPlace));
    row(field("From PIN", g.fromPin), field("To GSTIN", g.toGstin));
    row(field("To name", g.toName), field("To address", g.toAddr1));
    row(field("To place", g.toPlace), field("To PIN", g.toPin));
    row(field("Distance, km", g.distanceKm), field("Vehicle number", g.vehicleNo));
    row(field("Transporter ID", g.transporterId), field("Transporter name", g.transporterName));
    row(field("Transport document number", g.transDocNo), field("Transport document date", g.transDocDate));
    // Re-preparing (say after a typo) starts from what was prepared last time.
    var last = c.prepared;
    if (last) {
      var iso = function (d) { var m = /^(\d{2})\/(\d{2})\/(\d{4})$/.exec(d || ""); return m ? m[3] + "-" + m[2] + "-" + m[1] : ""; };
      g.supplyType.value = last.supplyType; g.subSupplyType.value = last.subSupplyType; g.subSupplyDesc.value = last.subSupplyDesc;
      g.docType.value = last.docType; g.docNo.value = last.docNo; g.docDate.value = iso(last.docDate);
      g.fromGstin.value = last.fromGstin; g.fromName.value = last.fromTrdName; g.fromAddr1.value = last.fromAddr1; g.fromPlace.value = last.fromPlace; g.fromPin.value = last.fromPincode;
      g.toGstin.value = last.toGstin; g.toName.value = last.toTrdName; g.toAddr1.value = last.toAddr1; g.toPlace.value = last.toPlace; g.toPin.value = last.toPincode;
      g.distanceKm.value = last.transDistance; g.vehicleNo.value = last.vehicleNo; g.transporterId.value = last.transporterId;
      g.transporterName.value = last.transporterName; g.transDocNo.value = last.transDocNo; g.transDocDate.value = iso(last.transDocDate);
    }
    var vol = el("input"); vol.type = "checkbox"; vol.id = pid("vol");
    if (c.verdict.outcome === "not_needed") {
      var vl = el("label", "check"); vl.appendChild(vol); vl.appendChild(document.createTextNode(" The check says none is needed; generate one anyway (Rule 138(3), first proviso)"));
      var vf = el("div", "field"); vf.appendChild(vl); f.appendChild(vf);
    }
    var out = el("div");
    var btns = el("div", "btnrow"), go = el("button", "btn primary", "Prepare request");
    go.type = "submit"; btns.appendChild(go); f.appendChild(btns);
    f.appendChild(out);
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var body = {
        supplyType: g.supplyType.value, subSupplyType: Number(g.subSupplyType.value), subSupplyDesc: g.subSupplyDesc.value,
        docType: g.docType.value, docNo: g.docNo.value, docDate: g.docDate.value,
        from: { gstin: g.fromGstin.value, name: g.fromName.value, addr1: g.fromAddr1.value, addr2: "", place: g.fromPlace.value, pin: g.fromPin.value },
        to: { gstin: g.toGstin.value, name: g.toName.value, addr1: g.toAddr1.value, addr2: "", place: g.toPlace.value, pin: g.toPin.value },
        distanceKm: parseInt(g.distanceKm.value, 10) || 0,
        transporterId: g.transporterId.value, transporterName: g.transporterName.value,
        transDocNo: g.transDocNo.value, transDocDate: g.transDocDate.value, vehicleNo: g.vehicleNo.value,
        voluntary: vol.checked
      };
      api("POST", "/api/checks/" + c.id + "/prepare", body).then(function (res) {
        clear(out);
        var issues = res.issues || [];
        if (issues.length) {
          var ul = el("ul", "issues");
          issues.forEach(function (i) { ul.appendChild(el("li", i.level, (i.level === "error" ? "Fix: " : "Check: ") + i.msg)); });
          out.appendChild(ul);
        }
        if (!res.request) { out.insertBefore(el("p", "flash", "Not prepared: fix the points marked Fix."), out.firstChild); out.firstChild.setAttribute("data-level", "bad"); return; }
        return load().then(function () { openSaved(c.id); flash("Request prepared for check " + c.id + ". Nothing was sent.", "ok"); });
      }).catch(fail);
    });
    box.appendChild(f);

    if (c.prepared) {
      var p = el("div", "prepared");
      p.appendChild(el("p", null, "Prepared, not sent. Submit it through your GSP or API client, or key the same details into the portal. Then type the number the portal gives you below."));
      var a = el("a", "btn ghost", "Download request body (JSON)");
      a.href = "/api/checks/" + c.id + "/request.json"; a.setAttribute("download", "");
      p.appendChild(a);
      var pre = el("pre"); pre.tabIndex = 0; pre.textContent = JSON.stringify(c.prepared, null, 2);
      p.appendChild(pre);
      var acts = el("div", "acts rowcard"), ew = input(pid("ewb"), "text", "12-digit, or 14-digit from 1 Jan 2027", "numeric");
      var lab = el("label", "small", "E-way bill number from the portal"); lab.htmlFor = ew.id;
      var rec = el("button", null, "Record number"); rec.type = "button";
      rec.addEventListener("click", function () {
        api("POST", "/api/checks/" + c.id + "/ewb", { ewbNo: ew.value }).then(function () {
          return load().then(function () { openSaved(c.id); flash("E-way bill number recorded against check " + c.id + ".", "ok"); });
        }).catch(fail);
      });
      p.appendChild(lab); acts.appendChild(ew); acts.appendChild(rec); p.appendChild(acts);
      box.appendChild(p);
    }
  }

  /* ---------- exemption list ---------- */
  function renderEntries() {
    var q = matchKey(byId("list-q").value), box = byId("entries");
    clear(box);
    var confirmed = state.entries.filter(function (e) { return e.confirmed; }).length;
    byId("list-summary").textContent = state.entries.length + " entries, " + confirmed + " confirmed by you, " + (state.entries.length - confirmed) + " not yet confirmed.";
    var shown = state.entries.filter(function (e) { return !q || matchKey(e.text + e.hsn + "sno" + e.serial).indexOf(q) >= 0; });
    if (!shown.length) { box.appendChild(el("p", "empty", "No entry matches. Not in this list means not in this tool's data, not that the goods are taxable: check the notification and add the entry below.")); return; }
    var rows = el("div", "rows");
    shown.forEach(function (e) {
      var c = el("div", "rowcard"), top = el("div", "top");
      top.appendChild(el("span", "t", "S.No. " + e.serial + " · " + e.hsn));
      top.appendChild(el("span", e.confirmed ? "chip green" : "chip amber", e.confirmed ? "Confirmed " + e.confirmedOn : "Unconfirmed"));
      c.appendChild(top);
      c.appendChild(el("div", "entrytext", e.text));
      var tests = [];
      if (e.prepackTest) tests.push("exempt only if not pre-packaged and labelled");
      if (e.deoiledCake === "ask") tests.push("asks per line whether the goods are de-oiled cake");
      if (e.deoiledCake === "unclear") tests.push("not settled whether this is de-oiled cake: never excused by the tool");
      c.appendChild(el("div", "meta", "Notification " + e.notification + " · in force " + e.from + (e.to ? " to " + e.to : " onwards") + " · version " + e.version + (tests.length ? " · " + tests.join("; ") : "")));
      c.appendChild(el("div", "meta", "Source: " + e.source + (e.confirmed ? " · You confirmed: " + e.confirmedNote : "")));
      var acts = el("div", "acts");
      if (!e.confirmed) {
        var note = input("cn-" + e.key.replace(/[^A-Za-z0-9]/g, "-"), "text", "what you compared it with, e.g. Gazette PDF p. 3");
        note.setAttribute("aria-label", "What you compared S.No. " + e.serial + " with");
        var ok = el("button", null, "Confirm against the notification"); ok.type = "button";
        ok.addEventListener("click", function () {
          api("POST", "/api/entry/confirm", { key: e.key, version: e.version, note: note.value }).then(function () {
            return load().then(function () { flash("S.No. " + e.serial + " confirmed.", "ok"); });
          }).catch(fail);
        });
        acts.appendChild(note); acts.appendChild(ok);
      }
      var ed = el("button", null, "Correct this entry"); ed.type = "button";
      ed.addEventListener("click", function () { loadEntryForm(e); });
      acts.appendChild(ed);
      c.appendChild(acts);
      rows.appendChild(c);
    });
    box.appendChild(rows);
  }
  byId("list-q").addEventListener("input", renderEntries);

  var pendingStale = null; // a correction waiting for "save anyway"
  function loadEntryForm(e) {
    pendingStale = null;
    byId("entry-form-title").textContent = e ? "Correct S.No. " + e.serial : "Add an entry from the notification";
    byId("e-key").value = e ? e.key : "";
    byId("e-notification").value = e ? e.notification : "10/2025-Central Tax (Rate)";
    byId("e-serial").value = e ? e.serial : "";
    byId("e-serial").disabled = !!e;
    byId("e-hsn").value = e ? e.hsn : "";
    byId("e-cake").value = e ? e.deoiledCake : "no";
    byId("e-text").value = e ? e.text : "";
    byId("e-prepack").checked = e ? e.prepackTest : false;
    byId("e-from").value = e ? e.from : "";
    byId("e-to").value = e ? e.to : "";
    byId("e-source").value = e ? e.source : "";
    byId("e-save").textContent = "Save entry";
    flash("", null, byId("entry-msg"));
    if (e) byId("entry-form-card").scrollIntoView({ behavior: "smooth", block: "start" });
  }
  byId("e-cancel").addEventListener("click", function () { loadEntryForm(null); });
  byId("entry-form").addEventListener("input", function () { pendingStale = null; byId("e-save").textContent = "Save entry"; });
  byId("entry-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var serial = byId("e-serial").value.trim(), key = byId("e-key").value;
    var notif = byId("e-notification").value.trim();
    var e = {
      key: key || (notif.split("-")[0].trim() + ":" + serial), version: 0, notification: notif, serial: serial,
      hsn: byId("e-hsn").value.trim(), text: byId("e-text").value.trim(), prepackTest: byId("e-prepack").checked,
      deoiledCake: byId("e-cake").value, from: byId("e-from").value, to: byId("e-to").value, source: byId("e-source").value.trim(), confirmed: false
    };
    var msg = byId("entry-msg");
    var save = function () {
      return api("PUT", "/api/entry", e).then(function (r) {
        var stale = r.staleChecks || [];
        return load().then(function () {
          loadEntryForm(null);
          flash("Saved. Confirm it in the list once you have compared it with the notification." + (stale.length ? " Saved checks " + stale.join(", ") + " keep the old wording they were decided on." : ""), "ok", msg);
        });
      });
    };
    if (pendingStale) { save().catch(function (err) { flash(err.message, "bad", msg); }); return; }
    api("PUT", "/api/entry?dry=1", e).then(function (r) {
      var stale = r.staleChecks || [];
      if (!stale.length) return save();
      pendingStale = stale;
      byId("e-save").textContent = "Save anyway";
      flash("Saved checks " + stale.join(", ") + " were decided on the current wording of this entry. They will keep that old wording and their old answer; check them again if the correction matters to them. Press Save anyway to go on.", "bad", msg);
    }).catch(function (err) { flash(err.message, "bad", msg); });
  });

  /* ---------- settings ---------- */
  function paiseToInput(p) { return (p / 100).toFixed(2).replace(/\.00$/, ""); }
  function parseRupeesToPaise(s) {
    // A comma only as a thousands separator (1,00,000 or 100,000), never a decimal comma.
    var t = String(s).trim().replace(/^₹\s*/, "");
    if (!/^(\d+|\d{1,3}(,\d{3})+|\d{1,2}(,\d{2})*,\d{3})(\.\d{1,2})?$/.test(t)) return null;
    t = t.replace(/,/g, "");
    var parts = t.split("."), frac = ((parts[1] || "") + "00").slice(0, 2);
    return Number(parts[0]) * 100 + Number(frac);
  }
  function parseMilli(s) {
    var t = String(s).trim();
    if (!/^\d+(\.\d{1,3})?$/.test(t)) return null;
    var parts = t.split("."), frac = ((parts[1] || "") + "000").slice(0, 3);
    return Number(parts[0]) * 1000 + Number(frac);
  }

  function fillParams(p) {
    byId("p-threshold").value = paiseToInput(p.thresholdPaise);
    byId("p-weigh").value = p.weighbridgeKm;
    byId("p-pack").value = String(p.packLimitMilli / 1000);
    byId("p-age").value = p.maxDocAgeDays;
    byId("p-from").value = p.listFrom;
  }
  function renderSettings() {
    fillParams(state.params);
    var box = byId("limits"); clear(box);
    if (!state.stateLimits.length) { box.appendChild(el("p", "empty", "No State limits set.")); return; }
    var rows = el("div", "rows");
    state.stateLimits.forEach(function (l) {
      var name = (state.states.filter(function (s) { return s.code === l.state; })[0] || {}).name || l.state;
      var c = el("div", "rowcard");
      c.appendChild(el("div", "t", name + ": " + rs(l.limitPaise)));
      c.appendChild(el("div", "meta", "Source: " + l.source + " · set " + l.setOn));
      rows.appendChild(c);
    });
    box.appendChild(rows);
  }
  byId("p-reset").addEventListener("click", function () { fillParams(state.defaults); flash("Defaults put back in the form. Press Save figures to keep them.", "ok"); });
  byId("params-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var t = parseRupeesToPaise(byId("p-threshold").value), pack = parseMilli(byId("p-pack").value);
    if (t === null) return fail(new Error("The value limit must be an amount in rupees, e.g. 50000."));
    if (pack === null) return fail(new Error("The pack-size limit must be a number of kg or litres, at most three decimals."));
    var p = { thresholdPaise: t, weighbridgeKm: parseInt(byId("p-weigh").value, 10) || 0, packLimitMilli: pack,
      maxDocAgeDays: parseInt(byId("p-age").value, 10) || 0, listFrom: byId("p-from").value };
    api("PUT", "/api/params", p).then(function () { return load().then(function () { flash("Figures saved. New checks use them; saved checks keep theirs.", "ok"); }); }).catch(fail);
  });
  byId("limit-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "/api/state-limit", { state: Number(byId("l-state").value) || 0, limitRs: byId("l-limit").value, source: byId("l-source").value, clear: false })
      .then(function () { return load().then(function () { flash("State limit saved.", "ok"); }); }).catch(fail);
  });
  byId("l-clear").addEventListener("click", function () {
    api("PUT", "/api/state-limit", { state: Number(byId("l-state").value) || 0, limitRs: "", source: "", clear: true })
      .then(function () { return load().then(function () { flash("State limit removed.", "ok"); }); }).catch(fail);
  });

  load().then(function () { newCheck(); loadEntryForm(null); });
})();
