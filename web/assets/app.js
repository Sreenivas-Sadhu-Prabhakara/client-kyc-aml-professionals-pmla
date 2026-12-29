/* Client KYC/AML for professionals (PMLA) — the local interface.
 *
 * Every rule lives in the Go package behind /api: the scope decision, the
 * beneficial-owner threshold test, the risk model, the retention clocks and the
 * hash chain are all worked out there and tested there. This file reads the
 * answers and draws them, so there is no second copy of any rule to drift out of
 * step. Everything is built with createElement and textContent, never innerHTML,
 * because a client name or a note is whatever the operator typed and goes into
 * the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) window.scrollTo({ top: 0, behavior: "smooth" });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      var v = params[k];
      if (v === undefined || v === null || v === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(v));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  function formatBps(bps) {
    var whole = Math.floor(bps / 100), frac = bps % 100;
    if (frac === 0) return String(whole);
    if (frac % 10 === 0) return whole + "." + (frac / 10);
    return whole + "." + (frac < 10 ? "0" + frac : frac);
  }
  function parseBpsInput(raw) {
    // Mirror of the Go parser's shape for the one field the UI needs live (the
    // threshold); the server is the authority and re-checks on save.
    var s = String(raw).trim();
    if (s.indexOf(",") >= 0) return null;
    if (!/^\d{0,3}(\.\d{1,2})?$/.test(s) || s === "") return null;
    var parts = s.split("."), whole = parseInt(parts[0] || "0", 10);
    var frac = parts[1] ? (parts[1].length === 1 ? parseInt(parts[1], 10) * 10 : parseInt(parts[1], 10)) : 0;
    var bps = whole * 100 + frac;
    return bps > 10000 ? null : bps;
  }

  var state = null, asOf = "", correctionSeq = 0;

  function currentAsOf() { var v = byId("asof").value; return v || undefined; }

  /* ---------- tabs ---------- */
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    if (name === "records") loadRecords();
    if (name === "log") loadLog();
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- state ---------- */
  function loadState() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      renderDraft(s);
      renderChain(s.chain);
      renderActivities(s.activities);
      renderFactors(s.factors);
      fillSettings(s);
      byId("watch-size").textContent = s.watchlistSize;
    });
  }

  function renderDraft(s) {
    var b = byId("draft-banner");
    if (s.draft) {
      b.textContent = "DRAFT register — the beneficial-owner threshold and the two retention periods under Settings have not been confirmed against the current rules. Every record and export is marked DRAFT until you confirm them.";
      b.setAttribute("data-level", "warn");
      b.hidden = false;
    } else {
      b.textContent = "Figures confirmed. Records still depend on what you typed; this tool makes nobody compliant.";
      b.setAttribute("data-level", "ok");
      b.hidden = false;
    }
  }

  function renderChain(chain) {
    var n = byId("chain-state");
    if (chain.count === 0) { n.textContent = "no records yet"; n.className = "chainline"; return; }
    if (chain.ok) { n.textContent = "✓ intact (" + chain.count + " records)"; n.className = "chainline ok"; }
    else { n.textContent = "✗ BROKEN at record #" + chain.brokenAt + " — " + chain.detail; n.className = "chainline bad"; }
  }

  /* ---------- activities & scope ---------- */
  function renderActivities(acts) {
    var box = byId("activities"); clear(box);
    acts.forEach(function (a) {
      var lab = el("label", a.covered ? "covered" : "notcovered");
      var cb = el("input"); cb.type = "checkbox"; cb.value = a.code; cb.setAttribute("data-act", "1");
      cb.addEventListener("change", previewScope);
      var txt = el("span");
      txt.appendChild(el("span", null, a.label));
      txt.appendChild(el("span", "tag2", (a.covered ? "Covered · " : "Not covered · ") + a.note));
      lab.appendChild(cb); lab.appendChild(txt);
      box.appendChild(lab);
    });
  }
  function selectedActivities() {
    return Array.prototype.map.call(document.querySelectorAll("[data-act]:checked"), function (c) { return c.value; });
  }
  function previewScope() {
    var codes = selectedActivities();
    api("GET", "/api/scope" + query({ codes: codes.join(",") })).then(function (v) {
      var box = byId("scope-verdict"); clear(box);
      var cls = v.state === "covered" ? "yes" : v.state === "unknownActivity" ? "warn" : "no";
      var d = el("div", "verdict " + cls);
      d.appendChild(el("div", "k", "Scope of this engagement"));
      d.appendChild(el("div", "v", v.headline));
      if (v.covered.length) {
        var ul = el("ul");
        v.covered.forEach(function (a) { ul.appendChild(el("li", null, "Covered: " + a.label)); });
        d.appendChild(ul);
      }
      d.appendChild(el("span", "unv", "scope read from one source — check current notifications"));
      box.appendChild(d);
    }).catch(fail);
  }

  /* ---------- factors & risk ---------- */
  function renderFactors(factors) {
    var box = byId("factors"); clear(box);
    factors.forEach(function (f) {
      var lab = el("label", f.weight);
      var cb = el("input"); cb.type = "checkbox"; cb.value = f.code; cb.setAttribute("data-factor", "1");
      cb.addEventListener("change", previewRisk);
      var txt = el("span");
      txt.appendChild(el("span", null, f.label));
      txt.appendChild(el("span", "tag2", f.weight + " weight"));
      lab.appendChild(cb); lab.appendChild(txt);
      box.appendChild(lab);
    });
    byId("r-pep").addEventListener("change", previewRisk);
  }
  function selectedFactors() {
    var codes = Array.prototype.map.call(document.querySelectorAll("[data-factor]:checked"), function (c) { return c.value; });
    if (byId("r-pep").checked && codes.indexOf("pep") < 0) codes.push("pep");
    return codes;
  }
  function previewRisk() {
    api("GET", "/api/risk" + query({ factors: selectedFactors().join(",") })).then(function (v) {
      var box = byId("risk-verdict"); clear(box);
      var d = el("div", "verdict " + v.rating);
      d.appendChild(el("div", "k", "Risk rating (this tool's own model)"));
      d.appendChild(el("div", "v", v.rating.toUpperCase()));
      if (v.drivers.length) {
        var ul = el("ul");
        v.drivers.forEach(function (f) { ul.appendChild(el("li", null, f.label + " (" + f.weight + ")")); });
        d.appendChild(ul);
      }
      box.appendChild(d);
    }).catch(fail);
  }

  /* ---------- owners ---------- */
  function ownerRow(name, pct, note) {
    var row = el("div", "owner-row");
    var f1 = el("div", "field"); var l1 = el("label", null, "Name"); var i1 = el("div", "inp");
    var n = el("input"); n.type = "text"; n.setAttribute("data-owner-name", "1"); if (name) n.value = name;
    i1.appendChild(n); f1.appendChild(l1); f1.appendChild(i1);
    var f2 = el("div", "field"); var l2 = el("label", null, "Ownership %"); var i2 = el("div", "inp");
    var p = el("input"); p.type = "text"; p.inputMode = "decimal"; p.setAttribute("data-owner-pct", "1"); if (pct) p.value = pct;
    i2.appendChild(p); f2.appendChild(l2); f2.appendChild(i2);
    var rm = el("button", null, "Remove"); rm.type = "button";
    rm.addEventListener("click", function () { row.remove(); });
    row.appendChild(f1); row.appendChild(f2); row.appendChild(rm);
    if (note) row.setAttribute("data-owner-note", note);
    return row;
  }
  function collectOwners() {
    var out = [];
    document.querySelectorAll("#owners .owner-row").forEach(function (row) {
      var name = row.querySelector("[data-owner-name]").value.trim();
      var pct = row.querySelector("[data-owner-pct]").value.trim();
      if (!name && !pct) return;
      out.push({ name: name, ownership: pct, note: row.getAttribute("data-owner-note") || "" });
    });
    return out;
  }
  byId("owner-add").addEventListener("click", function () { byId("owners").appendChild(ownerRow()); });

  function toggleOwners() {
    byId("owners-section").hidden = byId("r-type").value !== "entity";
  }
  byId("r-type").addEventListener("change", toggleOwners);

  /* ---------- record form ---------- */
  function clearForm() {
    byId("record-form").reset();
    clear(byId("owners")); clear(byId("scope-verdict")); clear(byId("risk-verdict")); clear(byId("owner-preview"));
    correctionSeq = 0;
    byId("correction-box").hidden = true;
    byId("r-save").textContent = "Save this record";
    toggleOwners();
  }
  byId("r-clear").addEventListener("click", clearForm);

  byId("record-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var draft = {
      clientId: byId("r-id").value, clientName: byId("r-name").value, clientType: byId("r-type").value,
      activities: selectedActivities(), idType: byId("r-idtype").value, idRef: byId("r-idref").value,
      idNote: byId("r-idnote").value, owners: byId("r-type").value === "entity" ? collectOwners() : [],
      pepDeclared: byId("r-pep").checked, pepNote: byId("r-pepnote").value, riskFactors: selectedFactors().filter(function (c) { return c !== "pep"; }),
      relationshipStart: byId("r-relstart").value, transactionDate: byId("r-txn").value,
      relationshipEnd: byId("r-relend").value, accountClosed: byId("r-closed").value,
      supersedes: correctionSeq, reason: byId("r-reason").value
    };
    api("POST", "/api/record", draft).then(function (saved) {
      flash("Saved record #" + saved.seq + " for " + saved.clientName + ".", "ok");
      clearForm();
      return loadState();
    }).then(function () { showTab("records"); }).catch(fail);
  });

  /* ---------- correction: load a record into the form ---------- */
  function correct(seq) {
    api("GET", "/api/record" + query({ seq: seq })).then(function (e) {
      clearForm();
      correctionSeq = e.seq;
      byId("r-id").value = e.clientId; byId("r-name").value = e.clientName; byId("r-type").value = e.clientType;
      byId("r-idtype").value = e.idType || ""; byId("r-idref").value = e.idRef || ""; byId("r-idnote").value = e.idNote || "";
      byId("r-pep").checked = !!e.pepDeclared; byId("r-pepnote").value = e.pepNote || "";
      byId("r-relstart").value = e.relationshipStart || ""; byId("r-txn").value = e.transactionDate || "";
      byId("r-relend").value = e.relationshipEnd || ""; byId("r-closed").value = e.accountClosed || "";
      (e.activities || []).forEach(function (c) { var cb = document.querySelector('[data-act][value="' + cssEsc(c) + '"]'); if (cb) cb.checked = true; });
      (e.riskFactors || []).forEach(function (c) { var cb = document.querySelector('[data-factor][value="' + cssEsc(c) + '"]'); if (cb) cb.checked = true; });
      toggleOwners();
      (e.owners || []).forEach(function (o) { byId("owners").appendChild(ownerRow(o.name, formatBps(o.ownershipBps), o.note)); });
      byId("correction-box").hidden = false;
      byId("correction-seq").textContent = "#" + e.seq;
      byId("r-save").textContent = "Save the correction";
      previewScope(); previewRisk();
      showTab("record");
      flash("Correcting record #" + e.seq + ". The original stays on the log.", "warn");
    }).catch(fail);
  }
  function cssEsc(s) { return String(s).replace(/["\\]/g, "\\$&"); }

  /* ---------- client records ---------- */
  function loadRecords() {
    api("GET", "/api/records" + query({ asOf: currentAsOf() })).then(function (r) {
      renderCounts(r.counts);
      renderLookAlikes(state ? state.clientLookAlikes : []);
      var body = byId("records-body"); clear(body);
      byId("records-empty").hidden = r.records.length > 0;
      r.records.forEach(function (cr) { body.appendChild(recordCard(cr)); });
      byId("export-link").setAttribute("href", "api/export.csv" + query({ asOf: currentAsOf() }));
    }).catch(fail);
  }
  function renderCounts(c) {
    var box = byId("records-counts"); clear(box);
    [["Clients", c.clients, "grey"], ["High", c.high, "red"], ["Medium", c.medium, "amber"], ["Low", c.low, "green"],
     ["Retaining", c.retaining, "grey"], ["May dispose", c.mayDispose, "grey"]].forEach(function (p) {
      var cc = el("div", "c " + p[2]); cc.appendChild(el("div", "n", p[1])); cc.appendChild(el("div", "l", p[0])); box.appendChild(cc);
    });
  }
  function renderLookAlikes(pairs) {
    var box = byId("client-lookalikes"); clear(box);
    if (!pairs || !pairs.length) return;
    var d = el("div", "lookalikes");
    d.appendChild(el("strong", null, "Look-alike client names — the same client may be on file twice: "));
    d.appendChild(el("span", null, pairs.map(function (p) { return '"' + p.a + '" / "' + p.b + '"'; }).join("; ")));
    box.appendChild(d);
  }
  function recordCard(cr) {
    var e = cr.entry;
    var card = el("div", "rec " + cr.risk.rating);
    var head = el("div", "head");
    head.appendChild(el("span", "nm", e.clientName));
    head.appendChild(el("span", "ref", e.clientId + " · " + (e.clientType === "entity" ? "entity" : "individual")));
    head.appendChild(el("span", "chip " + cr.risk.rating, "risk " + cr.risk.rating));
    head.appendChild(el("span", "chip", "scope: " + cr.scope.state));
    card.appendChild(head);

    var dl = el("dl");
    function cell(label, value, cls) { var d = el("div"); d.appendChild(el("dt", null, label)); d.appendChild(el("dd", cls, value || "—")); dl.appendChild(d); }
    cell("Transaction", e.transactionDate);
    cell("Keep txn records until", cr.retention.transaction.keepUntil || "clock not started", cr.retention.transaction.state === "mayDispose" ? "warn" : "");
    cell("Keep identity records until", cr.retention.identity.keepUntil || "clock not started", cr.retention.identity.state === "mayDispose" ? "warn" : "");
    cell("May dispose from", cr.retention.disposeFrom || "not yet — keep everything", cr.retention.state === "mayDispose" ? "warn" : "");
    card.appendChild(dl);

    if (e.clientType === "entity") {
      var bos = el("div", "bos");
      if (cr.owners.beneficial.length) {
        bos.appendChild(el("strong", null, "Beneficial owners (> " + formatBps(cr.owners.thresholdBps) + "%): "));
        cr.owners.beneficial.forEach(function (o) { bos.appendChild(el("span", "b", o.name + " — " + formatBps(o.ownershipBps) + "%")); });
      } else {
        bos.appendChild(el("strong", null, "No single holding over the threshold."));
      }
      card.appendChild(bos);
      if (cr.owners.warnings && cr.owners.warnings.length) {
        var w = el("div", "warns"); cr.owners.warnings.forEach(function (m) { w.appendChild(el("p", null, m)); }); card.appendChild(w);
      }
    }
    var note = el("div", "warns");
    note.appendChild(el("p", null, cr.retention.note));
    if (cr.screen.state !== "matched") note.appendChild(el("p", null, "Screening: " + cr.screen.headline));
    card.appendChild(note);
    // A watchlist hit is the loudest thing on the card, never the quietest: it
    // gets a red alert box with each match, so a matched client is never the one
    // card that shows no screening line.
    if (cr.screen.state === "matched") {
      var sb = el("div", "matchbox matched");
      sb.appendChild(el("h4", null, "Watchlist match — review each hit"));
      sb.appendChild(el("p", null, cr.screen.headline));
      var sul = el("ul");
      cr.screen.matches.forEach(function (m) {
        sul.appendChild(el("li", null, m.entry.name + " — " + (m.entry.category || "no category") + " (" + m.kind + " match" + (m.entry.source ? ", " + m.entry.source : "") + ")"));
      });
      sb.appendChild(sul);
      card.appendChild(sb);
    }

    var row = el("div", "btnrow");
    var b = el("button", null, "Correct this record"); b.type = "button";
    b.addEventListener("click", function () { correct(e.seq); });
    row.appendChild(b); card.appendChild(row);
    return card;
  }

  /* ---------- screen ---------- */
  byId("screen-run").addEventListener("click", runScreen);
  byId("screen-name").addEventListener("keydown", function (e) { if (e.key === "Enter") runScreen(); });
  function runScreen() {
    var name = byId("screen-name").value.trim();
    if (!name) { flash("Enter a name to screen.", "warn"); return; }
    api("GET", "/api/screen" + query({ name: name })).then(function (r) {
      var box = byId("screen-result"); clear(box);
      var d = el("div", "matchbox " + (r.state === "matched" ? "matched" : r.state === "noList" ? "nolist" : "nomatch"));
      d.appendChild(el("h4", null, r.state === "matched" ? "Possible match — review each" : r.state === "noList" ? "Not screened" : "No match in your list"));
      d.appendChild(el("p", null, r.headline));
      if (r.matches.length) {
        var ul = el("ul");
        r.matches.forEach(function (m) { ul.appendChild(el("li", null, m.entry.name + " — " + (m.entry.category || "no category") + " (" + m.kind + " match" + (m.entry.source ? ", " + m.entry.source : "") + ")")); });
        d.appendChild(ul);
      }
      box.appendChild(d);
    }).catch(fail);
  }

  /* ---------- retention ---------- */
  byId("ret-run").addEventListener("click", function () {
    api("GET", "/api/retention" + query({ txn: byId("ret-txn").value, end: byId("ret-end").value, closed: byId("ret-closed").value, asOf: currentAsOf() })).then(function (s) {
      var box = byId("ret-result"); clear(box);
      box.appendChild(clockCard("Transaction records", s.transaction));
      box.appendChild(clockCard("Identity / due-diligence records", s.identity));
      var overall = el("div", "verdict " + (s.state === "mayDispose" ? "warn" : "no"));
      overall.appendChild(el("div", "k", "Overall"));
      overall.appendChild(el("div", "v", s.state === "mayDispose" ? "May dispose from " + s.disposeFrom : s.state === "incomplete" ? "Keep everything — a clock has not started" : "Keep everything until " + s.disposeFrom));
      overall.appendChild(el("div", "sub", s.note));
      box.appendChild(overall);
    }).catch(fail);
  });
  function clockCard(title, c) {
    var d = el("div", "verdict " + (c.state === "mayDispose" ? "warn" : "no"));
    d.appendChild(el("div", "k", title + " · counts from the " + c.anchorWhat));
    d.appendChild(el("div", "v", c.state === "notStarted" ? "Clock not started" : (c.state === "mayDispose" ? "Period ended " + c.keepUntil : "Keep until " + c.keepUntil)));
    d.appendChild(el("div", "sub", c.note));
    return d;
  }

  /* ---------- record log ---------- */
  function loadLog() {
    api("GET", "/api/log" + query({ asOf: currentAsOf() })).then(function (r) {
      renderChain(r.chain);
      var tb = byId("log-table").querySelector("tbody"); clear(tb);
      byId("log-empty").hidden = r.rows.length > 0;
      r.rows.forEach(function (row) {
        var e = row.entry, tr = el("tr", row.effective ? "" : "gone");
        tr.appendChild(el("td", "mono", "#" + e.seq));
        var c = el("td"); c.appendChild(el("span", null, e.clientName)); c.appendChild(el("span", "tag2", " " + e.clientId)); tr.appendChild(c);
        tr.appendChild(el("td", null, row.kind + (row.supersedes ? " of #" + row.supersedes : "")));
        var rc = el("td"); rc.appendChild(el("span", "chip " + row.riskRating + (row.effective ? "" : " gone"), row.riskRating)); tr.appendChild(rc);
        tr.appendChild(el("td", "mono", (e.recordedAt || "").replace("T", " ").replace("Z", "")));
        tr.appendChild(el("td", null, row.effective ? "live" : "superseded by #" + row.supersededBy));
        var act = el("td");
        if (row.effective) { var b = el("button", null, "Correct"); b.type = "button"; b.addEventListener("click", function () { correct(e.seq); }); act.appendChild(b); }
        tr.appendChild(act);
        tb.appendChild(tr);
      });
    }).catch(fail);
  }

  /* ---------- settings ---------- */
  function fillSettings(s) {
    byId("s-firm").value = s.settings.firmName || "";
    byId("s-frn").value = s.settings.firmRegistrationNo || "";
    byId("s-fiu").value = s.settings.fiuRegistrationRef || "";
    byId("s-bo").value = formatBps(s.settings.boThresholdBps);
    byId("s-txnyears").value = s.settings.txnRetentionYears;
    byId("s-idyears").value = s.settings.identityRetentionYears;
    byId("s-confirmed").checked = !!s.settings.confirmed;
    byId("cite-bo").textContent = s.citations.BOThreshold.Note;
    byId("cite-txn").textContent = s.citations.TxnRetention.Note;
    byId("cite-id").textContent = s.citations.IDRetention.Note;
    byId("fiu-note").textContent = s.citations.FIURegistration.Note;
  }
  byId("settings-save").addEventListener("click", function () {
    var bps = parseBpsInput(byId("s-bo").value);
    if (bps === null) { flash("The beneficial-owner threshold must be a percentage written with a point, 0 to 100 — not a comma.", "bad"); return; }
    var body = {
      firmName: byId("s-firm").value, firmRegistrationNo: byId("s-frn").value, fiuRegistrationRef: byId("s-fiu").value,
      boThresholdBps: bps, txnRetentionYears: parseInt(byId("s-txnyears").value, 10) || 0,
      identityRetentionYears: parseInt(byId("s-idyears").value, 10) || 0, confirmed: byId("s-confirmed").checked
    };
    api("POST", "/api/settings", body).then(function (s) { state = s; renderDraft(s); fillSettings(s); flash("Settings saved.", "ok"); }).catch(fail);
  });

  /* ---------- watchlist ---------- */
  byId("watch-add").addEventListener("click", function () {
    var name = byId("watch-one-name").value.trim();
    if (!name) { flash("Enter a name.", "warn"); return; }
    api("POST", "/api/watch", { name: name, category: byId("watch-one-cat").value, source: "manual" }).then(function () {
      byId("watch-one-name").value = ""; byId("watch-one-cat").value = "";
      flash("Added to the screening list.", "ok"); return loadState();
    }).catch(fail);
  });
  byId("watch-import").addEventListener("click", function () {
    var f = byId("watch-file").files[0];
    if (!f) { flash("Choose a CSV file first.", "warn"); return; }
    f.text().then(function (text) {
      return fetch("api/watchlist.csv" + query({ mode: byId("watch-mode").value }), { method: "POST", headers: { "Content-Type": "text/csv" }, body: text })
        .then(function (res) { return res.json().then(function (p) { if (!res.ok) throw new Error(p.error || res.status); return p; }); });
    }).then(function (r) {
      var box = byId("watch-report"); clear(box);
      box.appendChild(el("p", "hint", "Loaded " + r.imported + " names."));
      if (r.warnings && r.warnings.length) { var ul = el("ul", "warn-list"); r.warnings.forEach(function (m) { ul.appendChild(el("li", null, m)); }); box.appendChild(ul); }
      flash("Screening list updated.", "ok"); return loadState();
    }).catch(fail);
  });

  /* ---------- boot ---------- */
  byId("asof").addEventListener("change", function () {
    var active = document.querySelector("[data-tab][aria-pressed=true]");
    if (active) showTab(active.getAttribute("data-tab"));
  });
  toggleOwners();
  loadState().catch(function (e) { fail(e); });
})();
