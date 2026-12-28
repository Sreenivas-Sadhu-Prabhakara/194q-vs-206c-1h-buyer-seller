/* 194Q TDS Decider & Ledger: the local interface.
 *
 * Every rule lives in the Go package behind /api. This file sends what was
 * typed, exactly as typed, and draws the answers; it works no tax out itself.
 * Everything is built with createElement and textContent: a party name is
 * whatever the owner typed and goes into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function byId(id) { return document.getElementById(id); }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (response.status === 409) return { conflict: payload };
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* paise (an integer) to "Rs 1,23,456.78" */
  function rs(paise) {
    paise = paise || 0; // the API leaves zero amounts out
    var neg = paise < 0; if (neg) paise = -paise;
    var whole = Math.floor(paise / 100), p = paise % 100;
    var s = String(whole), out = s;
    if (s.length > 3) {
      var head = s.slice(0, -3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      if (head) parts.unshift(head);
      out = parts.join(",") + "," + s.slice(-3);
    }
    return (neg ? "-" : "") + "Rs " + out + "." + (p < 10 ? "0" : "") + p;
  }
  function rate(bp) {
    if (bp % 100 === 0) return (bp / 100) + "%";
    return String((bp / 100).toFixed(2)).replace(/0+$/, "") + "%";
  }
  function nameKey(s) { return s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); }

  var state = null;
  var pendingBody = null; // an entry waiting on the confirm box

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { flash(""); show(b.getAttribute("data-tab")); }); });

  /* ---------- verdict ---------- */
  function verdictBox(v) {
    var box = el("div", "verdict who-" + v.who);
    box.appendChild(el("p", "headline", v.headline));
    if (v.unchecked) box.appendChild(el("p", "warnline", v.unchecked));
    if (v.missing && v.missing.length) {
      var m = el("div", "missing");
      m.appendChild(el("strong", null, "To decide, answer:"));
      var ul = el("ul");
      v.missing.forEach(function (q) { ul.appendChild(el("li", null, q)); });
      m.appendChild(ul);
      box.appendChild(m);
    }
    if (v.section) {
      var dl = el("dl", "facts");
      [["Act", v.act], ["Provision", v.section + (v.paymentCode ? " · payment code " + v.paymentCode : "")],
       ["Rate", rate(v.normalBP) + ", or " + rate(v.noPANBP) + " without a valid PAN (" + v.noPANSection + ")"],
       ["Counted on", v.basis === "receipt" ? "money received" : "invoice booked or advance paid, whichever is earlier"],
       ["Return · certificate", v.returnForm + " · " + v.certificate]].forEach(function (p) {
        dl.appendChild(el("dt", null, p[0])); dl.appendChild(el("dd", null, p[1]));
      });
      box.appendChild(dl);
    } else if (v.act) {
      box.appendChild(el("p", "sub", v.act));
    }
    var why = el("details", "assumptions");
    why.appendChild(el("summary", null, "Why: the rules behind this answer"));
    var ol = el("ol");
    (v.reasons || []).forEach(function (r) { ol.appendChild(el("li", null, r)); });
    why.appendChild(ol);
    if (v.sources && v.sources.length) {
      var src = el("p", "srcs", "Sources: ");
      v.sources.forEach(function (u, i) {
        if (i) src.appendChild(document.createTextNode(" · "));
        var a = el("a", null, new URL(u).hostname); a.href = u; a.rel = "noreferrer"; src.appendChild(a);
      });
      why.appendChild(src);
    }
    box.appendChild(why);
    return box;
  }

  function roundedNote(taxable) {
    return "The threshold is crossed by " + rs(taxable) + ", but the tax on that rounds to nil at the paisa. The threshold has still been crossed: every rupee from here on is taxed.";
  }

  byId("decide-form").addEventListener("submit", function (ev) {
    ev.preventDefault(); flash("");
    var out = byId("decide-out"); clear(out);
    api("POST", "/api/decide", {
      date: byId("d-date").value, buyerOver: byId("d-buyer").value, sellerOver: byId("d-seller").value,
      sellerResident: byId("d-resident").value, noPAN: byId("d-nopan").checked, otherProvision: byId("d-other").checked,
      before: byId("d-before").value, amount: byId("d-amount").value
    }).then(function (r) {
      var res = el("div", "result-primary");
      if (r.verdict.who === "buyer-deducts" || r.verdict.who === "seller-collects") {
        res.appendChild(el("div", "k", (r.verdict.who === "buyer-deducts" ? "Buyer deducts" : "Seller collects") + " on this one"));
        res.appendChild(el("div", "v", rs(r.tax)));
        res.appendChild(el("div", "sub", splitText(r.before, r.amount, r.taxable) + " " + rate(r.rateBP) + " of " + rs(r.taxable) + "."));
        if (r.rounded) res.appendChild(el("div", "sub warnline", roundedNote(r.taxable)));
      } else {
        res.appendChild(el("div", "k", "Tax on this one"));
        res.appendChild(el("div", "v", r.verdict.who === "undecided" ? "Cannot say yet" : "Nil under this section"));
        res.appendChild(el("div", "sub", splitText(r.before, r.amount, r.taxable)));
      }
      out.appendChild(res);
      out.appendChild(verdictBox(r.verdict));
    }).catch(fail);
  });

  function splitText(before, amount, taxable) {
    var limit = state.rules.threshold, after = before + amount;
    if (taxable === 0) return "Counted this year after it: " + rs(after) + ". Still " + rs(limit - after) + " below the " + rs(limit) + " threshold.";
    if (before >= limit) return "The threshold was already passed before this, so all " + rs(amount) + " is above it.";
    return "The threshold bites inside this one: the first " + rs(limit - before) + " brings the year to " + rs(limit) + ", and the remaining " + rs(taxable) + " is above it.";
  }

  /* ---------- ledger ---------- */
  var roleText = { supplier: "you buy from them", customer: "you sell to them" };
  var deductorText = {
    "you": function (y) { return y.verdict.who === "seller-collects" ? "You collect this TCS from the buyer." : "You deduct this TDS from your payment to the supplier."; },
    "your supplier": function () { return "Your supplier collects this TCS from you."; },
    "your customer": function () { return "Your customer deducts this from what they pay you. Check that it reaches your annual tax statement (Form 26AS / AIS for periods up to March 2026; check the current name for later periods)."; }
  };

  function stat(label, value, cls) {
    var c = el("div", "c" + (cls ? " " + cls : ""));
    c.appendChild(el("div", "n", value)); c.appendChild(el("div", "l", label));
    return c;
  }

  function td(label, text, cls) { var c = el("td", cls, text); c.setAttribute("data-label", label); return c; }

  function renderYears() {
    var host = byId("years"); clear(host);
    var lg = state.ledger;
    if (!lg.years.length) {
      host.appendChild(el("p", "empty", lg.parties.length
        ? "No invoices or payments recorded yet. Add them under Record an entry."
        : "The ledger is empty. Start under Record an entry: add a party, say whether your turnover (and theirs) was over Rs 10 crore, then record invoices and payments. The worked example on the project page shows the shape."));
      return;
    }
    lg.years.slice().reverse().forEach(function (y) {
      var card = el("article", "year");
      var head = el("div", "yhead");
      head.appendChild(el("h3", null, y.name + " · " + y.fy));
      head.appendChild(el("span", "basis", roleText[y.role]));
      card.appendChild(head);
      var acts = y.verdict.who === "buyer-deducts" || y.verdict.who === "seller-collects";
      card.appendChild(verdictBox(y.verdict));
      if (acts && deductorText[y.deductor]) card.appendChild(el("p", "who-line", deductorText[y.deductor](y)));
      if (y.lookAlikes && y.lookAlikes.length) {
        card.appendChild(el("p", "warnline", "Look-alike party names on this ledger: " + y.lookAlikes.join(", ") + ". If they are the same business, their purchases share one Rs 50 lakh threshold and this year's total is understated."));
      }
      var counts = el("div", "counts");
      counts.appendChild(stat("counted this year", rs(y.counted)));
      counts.appendChild(stat(y.headroom > 0 ? "left before tax starts" : "Rs 50 lakh threshold", y.headroom > 0 ? rs(y.headroom) : "passed", y.headroom > 0 ? "" : "amber"));
      if (y.verdict.who === "undecided") {
        counts.appendChild(stat("tax due", "cannot say", "red"));
      } else {
        counts.appendChild(stat("tax due", rs(y.due)));
        counts.appendChild(stat("deducted / collected", rs(y.deducted)));
        counts.appendChild(stat(y.shortfall >= 0 ? "short" : "excess", rs(Math.abs(y.shortfall)), y.shortfall !== 0 ? "red" : "green"));
      }
      card.appendChild(counts);
      if (y.crossedAt) {
        var row = y.rows.filter(function (r) { return r.seq === y.crossedAt; })[0];
        card.appendChild(el("p", "cross", "The Rs 50,00,000 threshold was crossed on entry #" + row.seq + " (" + row.date + (row.ref ? ", " + row.ref : "") + "): tax applies to the last " + rs(y.crossedBy) + " of it, from the first rupee after the year's total reached Rs 50,00,000."));
      }
      if (acts && y.shortfall > 0) {
        card.appendChild(el("p", "warnline", rs(y.shortfall) + " was due on entries already recorded and has not been deducted or collected. Tax not deducted on time carries interest at 1% a month or part of a month (section 398 of the 2025 Act; section 201(1A) before), which this tool does not work out. Deducting it from a later invoice does not stop that interest."));
      }
      var wrap = el("div", "tablewrap"); wrap.tabIndex = 0; wrap.setAttribute("role", "region"); wrap.setAttribute("aria-label", "Entries for " + y.name + " " + y.fy);
      var table = el("table", "breakdown stack rows");
      var thead = el("thead"), tr = el("tr");
      ["Date", "Entry", "Counted", "Before it", "Above threshold", "Rate", "Tax due", "Deducted", ""].forEach(function (h, i) {
        tr.appendChild(el("th", i >= 2 && i <= 7 ? "num" : null, h));
      });
      thead.appendChild(tr); table.appendChild(thead);
      var body = el("tbody");
      y.rows.forEach(function (r) {
        var t = el("tr");
        t.appendChild(td("Date", r.date));
        var what = el("td"); what.setAttribute("data-label", "Entry");
        what.appendChild(el("span", null, "#" + r.seq + " " + (r.kind === "invoice" ? "Invoice" : (r.advance ? "Advance" : "Payment")) + (r.ref ? " " + r.ref : "")));
        var sub = el("span", "sub2", r.countedWhy + (r.noPAN ? " · no valid PAN" : "") + (r.supersedes ? " · replaces #" + r.supersedes + ": " + r.reason : "") + (r.note ? " · " + r.note : ""));
        what.appendChild(sub);
        t.appendChild(what);
        var counted = td("Counted", rs(r.counted), "num");
        if (r.counted !== r.paise) counted.appendChild(el("span", "sub2", "of " + rs(r.paise)));
        t.appendChild(counted);
        t.appendChild(td("Before it", rs(r.before), "num"));
        t.appendChild(td("Above threshold", rs(r.taxable), "num"));
        t.appendChild(td("Rate", acts ? rate(r.rateBP) : "—", "num"));
        var dueCell = td("Tax due", y.verdict.who === "undecided" ? "cannot say" : rs(r.due), "num");
        if (r.rounded) dueCell.appendChild(el("span", "sub2", "rounds to nil"));
        t.appendChild(dueCell);
        t.appendChild(td("Deducted", rs(r.deducted), "num"));
        var actions = el("td", "acts"); actions.setAttribute("data-label", "Change");
        var fix = el("button", null, "Correct"); fix.type = "button"; fix.setAttribute("aria-label", "Correct entry " + r.seq);
        fix.addEventListener("click", function () { startCorrect(r); });
        var cancel = el("button", "danger", "Cancel"); cancel.type = "button"; cancel.setAttribute("aria-label", "Cancel entry " + r.seq);
        cancel.addEventListener("click", function () { startVoid(r, actions); });
        actions.appendChild(fix); actions.appendChild(cancel);
        t.appendChild(actions);
        body.appendChild(t);
      });
      table.appendChild(body); wrap.appendChild(table); card.appendChild(wrap);
      host.appendChild(card);
    });
  }

  function startVoid(r, cell) {
    if (cell.querySelector("form")) return;
    var f = el("form", "voidform");
    var id = "void-" + r.seq;
    var lab = el("label", null, "Why cancel #" + r.seq + "?"); lab.htmlFor = id;
    var inp = el("input"); inp.type = "text"; inp.id = id; inp.autocomplete = "off";
    var go = el("button", "danger", "Cancel entry"); go.type = "submit";
    f.appendChild(lab); f.appendChild(inp); f.appendChild(go);
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      submitEntry({ kind: "void", supersedes: r.seq, reason: inp.value });
    });
    cell.appendChild(f); inp.focus();
  }

  function renderLog() {
    var body = byId("log-table").querySelector("tbody"); clear(body);
    var names = {};
    state.ledger.parties.forEach(function (p) { names[p.seq] = p.name; });
    var sup = state.ledger.superseded || {};
    state.ledger.entries.forEach(function (e) {
      var t = el("tr");
      t.appendChild(td("#", e.seq));
      t.appendChild(td("Recorded", e.recorded.replace("T", " ").slice(0, 16)));
      var what = "", detail = "";
      if (e.kind === "party") { what = "Party"; detail = e.name + " (" + roleText[e.role] + ")"; }
      else if (e.kind === "fact") {
        what = "Turnover answer";
        detail = (e.party ? names[e.party] : "Your business") + ", for " + e.fy + ": " + ({ yes: "over Rs 10 crore", no: "Rs 10 crore or less", "": "not known" })[e.over || ""] +
          (e.resident ? "; resident: " + e.resident : "");
      } else if (e.kind === "void") { what = "Cancellation"; detail = "cancels #" + e.supersedes + ": " + e.reason; }
      else { what = e.kind === "invoice" ? "Invoice" : "Payment"; detail = names[e.party] + ", " + e.date + ", " + rs(e.paise) + (e.ref ? ", " + e.ref : "") + (e.supersedes ? "; replaces #" + e.supersedes + ": " + e.reason : ""); }
      t.appendChild(td("What", what));
      t.appendChild(td("Detail", detail));
      t.appendChild(td("Status", sup[e.seq] ? "replaced or cancelled by #" + sup[e.seq] : (e.kind === "fact" ? "latest answer for its year wins" : "in force")));
      if (sup[e.seq]) t.className = "gone";
      body.appendChild(t);
    });
  }

  function fillSelect(sel, keepFirst, items) {
    var keep = sel.value;
    while (sel.options.length > keepFirst) sel.remove(keepFirst);
    items.forEach(function (p) { var o = el("option", null, p.name + " (" + p.role + ")"); o.value = String(p.seq); sel.appendChild(o); });
    sel.value = keep; if (sel.value !== keep) sel.selectedIndex = 0;
  }

  function render() {
    byId("data-file").textContent = state.dataFile;
    var ps = state.ledger.parties;
    fillSelect(byId("n-party"), 1, ps); fillSelect(byId("m-party"), 1, ps); fillSelect(byId("f-whose"), 1, ps);
    if (!byId("f-fy").value) byId("f-fy").value = state.fy;
    renderYears(); renderLog(); syncFact();
  }

  function load() {
    return api("GET", "/api/state").then(function (s) { state = s; render(); renderRules(); }).catch(fail);
  }

  /* ---------- next invoice ---------- */
  byId("next-form").addEventListener("submit", function (ev) {
    ev.preventDefault(); flash("");
    var out = byId("next-out"); clear(out);
    var party = parseInt(byId("n-party").value, 10);
    if (!party) { fail(new Error("Choose the party the invoice is with.")); return; }
    api("POST", "/api/next", { kind: "invoice", party: party, date: byId("n-date").value, amount: byId("n-amount").value,
      fromAdvance: byId("n-adv").value, noPAN: byId("n-nopan").checked }).then(function (n) {
      var y = n.year, r = n.row, res = el("div", "result-primary");
      var acts = y.verdict.who === "buyer-deducts" || y.verdict.who === "seller-collects";
      res.appendChild(el("div", "k", "Tax on this invoice, " + y.name + ", " + y.fy));
      res.appendChild(el("div", "v", y.verdict.who === "undecided" ? "Cannot say yet" : (acts ? rs(r.due) : "Nil under this section")));
      res.appendChild(el("div", "sub", "Counted before it this year: " + rs(r.before) + ". Counted on it: " + rs(r.counted) + ". Above the threshold: " + rs(r.taxable) + (acts ? " at " + rate(r.rateBP) : "") + "."));
      if (r.rounded) res.appendChild(el("div", "sub warnline", roundedNote(r.taxable)));
      if (y.verdict.basis === "receipt") res.appendChild(el("div", "sub warnline", "For this year TCS is counted on money received, not on invoices, so an invoice carries no tax here; record the receipt instead."));
      if (acts && n.shortfall > 0) res.appendChild(el("div", "sub warnline", "Separately, " + rs(n.shortfall) + " was due on earlier entries and is not shown as deducted. That is a default already, with interest running; it is not part of the figure above."));
      out.appendChild(res);
      out.appendChild(verdictBox(y.verdict));
    }).catch(fail);
  });

  /* ---------- record: party ---------- */
  byId("p-name").addEventListener("input", function () {
    var k = nameKey(this.value), hint = byId("p-similar");
    var near = k.length < 3 ? [] : state.ledger.parties.filter(function (p) { var o = nameKey(p.name); return o === k || o.indexOf(k) >= 0 || k.indexOf(o) >= 0; });
    hint.hidden = !near.length;
    hint.textContent = near.length ? "Already on the ledger and alike: " + near.map(function (p) { return p.name; }).join(", ") + ". If it is the same business, record against that party: one seller's purchases share one Rs 50 lakh threshold." : "";
  });
  byId("party-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    submitEntry({ kind: "party", name: byId("p-name").value, role: byId("p-role").value }, function () {
      byId("p-name").value = ""; byId("p-role").value = ""; byId("p-similar").hidden = true;
    });
  });

  /* ---------- record: fact ---------- */
  function syncFact() {
    var seq = parseInt(byId("f-whose").value, 10), p = null;
    state.ledger.parties.forEach(function (x) { if (x.seq === seq) p = x; });
    var show = !!p && p.role === "supplier";
    byId("f-resident-field").hidden = !show;
    if (!show) byId("f-resident").value = "";
  }
  byId("f-whose").addEventListener("change", syncFact);
  byId("fact-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    submitEntry({ kind: "fact", party: parseInt(byId("f-whose").value, 10) || 0, fy: byId("f-fy").value.trim(),
      over: byId("f-over").value, resident: byId("f-resident").value });
  });

  /* ---------- record: invoice or payment ---------- */
  var correcting = null;
  function syncKind() {
    var inv = byId("m-kind").value === "invoice";
    byId("m-adv-field").hidden = !inv;
    byId("m-advance-label").hidden = inv;
    // a value that belongs to the other kind must not ride along
    if (inv) byId("m-advance").checked = false; else byId("m-adv").value = "";
    byId("m-amount-label").firstChild.textContent = inv ? "Invoice value, excluding GST shown separately " : "Amount paid or received, GST included ";
  }
  byId("m-kind").addEventListener("change", syncKind);
  byId("m-party").addEventListener("change", function () { byId("m-adv").value = ""; byId("m-deducted").value = ""; });

  function moneyReset() {
    ["m-date", "m-ref", "m-amount", "m-adv", "m-deducted", "m-note", "m-reason"].forEach(function (id) { byId(id).value = ""; });
    ["m-advance", "m-nopan", "m-other"].forEach(function (id) { byId(id).checked = false; });
    stopCorrect();
  }
  function paiseText(p) { return p ? (p / 100).toFixed(2) : ""; }
  function startCorrect(r) {
    correcting = r;
    show("record");
    byId("m-party").value = String(r.party); byId("m-party").disabled = true;
    byId("m-kind").value = r.kind; syncKind();
    byId("m-date").value = r.date; byId("m-ref").value = r.ref || ""; byId("m-amount").value = paiseText(r.paise);
    byId("m-adv").value = paiseText(r.fromAdvance); byId("m-deducted").value = paiseText(r.deducted); byId("m-note").value = r.note || "";
    byId("m-advance").checked = !!r.advance; byId("m-nopan").checked = !!r.noPAN; byId("m-other").checked = !!r.otherProvision;
    byId("m-correcting").hidden = false; byId("m-reason-field").hidden = false;
    byId("m-correcting-text").textContent = "Correcting entry #" + r.seq + ". Saving records a new entry that replaces it; #" + r.seq + " stays on the record.";
    byId("m-submit").textContent = "Record correction";
    byId("m-amount").focus();
  }
  function stopCorrect() {
    correcting = null;
    byId("m-party").disabled = false;
    byId("m-correcting").hidden = true; byId("m-reason-field").hidden = true;
    byId("m-submit").textContent = "Record";
  }
  byId("m-cancel-correct").addEventListener("click", moneyReset);
  byId("money-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = { kind: byId("m-kind").value, party: parseInt(byId("m-party").value, 10) || 0, date: byId("m-date").value,
      ref: byId("m-ref").value, amount: byId("m-amount").value, fromAdvance: byId("m-adv").value, deducted: byId("m-deducted").value,
      note: byId("m-note").value, advance: byId("m-advance").checked, noPAN: byId("m-nopan").checked, otherProvision: byId("m-other").checked };
    if (correcting) { body.supersedes = correcting.seq; body.reason = byId("m-reason").value; }
    submitEntry(body, moneyReset);
  });

  /* ---------- saving, with the confirm step ---------- */
  var afterSave = null;
  function submitEntry(body, done) {
    flash("");
    api("POST", "/api/entries", body).then(function (r) {
      if (r.conflict) { askConfirm(body, r.conflict.changes, done); return; }
      byId("confirm").hidden = true;
      flash("Saved.", "ok");
      if (done) done();
      return load();
    }).catch(fail);
  }
  function askConfirm(body, changes, done) {
    pendingBody = body; afterSave = done;
    var rows = byId("confirm-rows"); clear(rows);
    changes.forEach(function (c) {
      var t = el("tr");
      t.appendChild(td("#", c.seq)); t.appendChild(td("Party", c.name)); t.appendChild(td("Date", c.date)); t.appendChild(td("Ref", c.ref || ""));
      t.appendChild(td("Tax due now", rs(c.oldDue), "num"));
      t.appendChild(td("After saving", c.gone ? "replaced or cancelled" : rs(c.newDue) + (c.deducted ? " (deducted " + rs(c.deducted) + ")" : ""), "num"));
      rows.appendChild(t);
    });
    show("record");
    byId("confirm").hidden = false;
    byId("confirm-yes").focus();
  }
  byId("confirm-yes").addEventListener("click", function () {
    if (!pendingBody) return;
    var b = pendingBody; b.confirm = true; pendingBody = null;
    submitEntry(b, afterSave);
  });
  byId("confirm-no").addEventListener("click", function () { pendingBody = null; byId("confirm").hidden = true; });

  /* ---------- rules ---------- */
  function renderRules() {
    byId("r-checked").textContent = state.rules.checkedOn;
    byId("r-through").textContent = state.rules.checkedThrough;
    var body = byId("rules-rows"); clear(body);
    state.rules.table.forEach(function (r) {
      var t = el("tr");
      t.appendChild(td("Rule", r.rule)); t.appendChild(td("Figure", r.figure));
      var s = el("td"); s.setAttribute("data-label", "Source");
      if (r.source) { var a = el("a", null, new URL(r.source).hostname); a.href = r.source; a.rel = "noreferrer"; s.appendChild(a); }
      else s.textContent = "this tool's own choice";
      t.appendChild(s); body.appendChild(t);
    });
  }

  syncKind();
  load();
})();
