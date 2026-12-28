/* Export Payment-Terms & Buyer-Risk Advisor — interface. All judgement is in
   the Go engine; this file only collects answers and draws the result. Text is
   set with textContent throughout, never innerHTML, and no style attribute is
   ever written (the page's policy forbids inline styles). */
(function () {
  "use strict";

  var state = null;      // last /api/state
  var lastAdvice = null; // last advice drawn in the Assess tab

  var $ = function (id) { return document.getElementById(id); };

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined && text !== null) e.textContent = text;
    return e;
  }
  function add(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }
  function opt(value, label) { var o = el("option", null, label); o.value = value; return o; }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }

  function flash(msg, level) {
    var f = $("flash");
    f.textContent = msg; f.dataset.level = level || ""; f.hidden = !msg;
  }

  function api(method, url, body) {
    var init = { method: method, headers: {} };
    if (body !== undefined) { init.body = JSON.stringify(body); init.headers["Content-Type"] = "application/json"; }
    return fetch(url, init).then(function (r) {
      return r.json().catch(function () { return { error: "The tool answered something unreadable (" + r.status + ")." }; })
        .then(function (data) { if (!r.ok) { var e = new Error(data.error || ("Error " + r.status)); e.data = data; throw e; } return data; });
    });
  }

  // ---------- tabs ----------
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.tab === name)); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) { b.addEventListener("click", function () { showTab(b.dataset.tab); }); });

  // ---------- state ----------
  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      $("data-file").textContent = s.dataFile;
      $("data-file-full").textContent = s.dataFile;
      $("sources").textContent = "FEMA    " + s.fema + "\n        " + s.femaSource + "\nUCP 600 " + s.ucpSource;
      fillCountrySelect(); fillCurrencySelect(); drawCountries(); drawMemos(); drawPolicy(s.policy);
    }).catch(function (e) { flash("Could not load your data: " + e.message, "bad"); });
  }

  function methodLabel(code) {
    for (var i = 0; i < state.methods.length; i++) if (state.methods[i].code === code) return state.methods[i].label;
    return code;
  }

  function ratingText(c) {
    if (c.highIncome) return "high income OECD or euro area (judged as 0)";
    if (c.rated) return "OECD category " + c.rating;
    return "no rating entered";
  }

  function fillCountrySelect() {
    var sel = $("d-country"), keep = sel.value;
    clear(sel);
    add(sel, opt("", state.countries.length ? "Not in my table (judged as unrated)" : "Your table is empty: add countries first"));
    state.countries.forEach(function (c) { add(sel, opt(c.code, c.name + " (" + c.code + ") · " + ratingText(c))); });
    sel.value = keep;
    if (sel.value !== keep) sel.value = "";
    countryNote();
  }

  function countryNote() {
    var code = $("d-country").value, n = $("country-note");
    if (!code) { n.textContent = "A country not in your table counts as unrated: the advice will not go past what your policy allows for an unrated country."; return; }
    var c = state.countries.filter(function (x) { return x.code === code; })[0];
    n.textContent = c ? (c.name + ": " + ratingText(c) + (c.source ? ", from " + c.source + " read on " + c.asOf : "") + (c.restricted ? ". Marked restricted." : ".")) : "";
  }

  function fillCurrencySelect() {
    var sel = $("d-currency"), keep = sel.value;
    clear(sel);
    add(sel, opt("", "Choose"));
    state.currencies.forEach(function (c) { add(sel, opt(c.code, c.code + " · " + c.name)); });
    sel.value = keep;
  }

  // ---------- the deal form ----------
  function market() { return $("d-market").value; }
  function syncForm() {
    var isIN = market() === "IN";
    document.querySelectorAll(".in-only").forEach(function (n) { n.hidden = !isIN; });
    document.querySelectorAll(".cover-only").forEach(function (n) { n.hidden = $("d-cover").value !== "yes"; });
    document.querySelectorAll(".lc-only").forEach(function (n) { n.hidden = $("d-haslc").value !== "yes"; });
    var kind = $("d-kind").value;
    $("start-label").textContent = !isIN || kind === "goods" || kind === "" ? "Planned shipment date" : kind === "services" ? "Invoice date" : "Date of sale from the warehouse";
    $("start-hint").textContent = isIN ? "the realisation period runs from this date" : "needed only to check an LC";
  }

  function readForm() {
    var out = {};
    $("deal-form").querySelectorAll("[name]").forEach(function (n) { out[n.name] = n.value; });
    return out;
  }

  function markStale() {
    if (lastAdvice) {
      var a = $("advice");
      if (!a.querySelector(".stale")) a.insertBefore(el("p", "stale", "You changed the form after this was worked out. Assess again before you rely on it or save it."), a.firstChild);
    }
  }

  function showProblems(err) {
    var box = $("problems"); clear(box);
    var list = err.data && err.data.problems;
    var panel = el("div", "problems");
    add(panel, el("p", "ptitle", list ? "Nothing was assessed. Fix these answers first:" : err.message));
    if (list) { var ul = el("ul"); list.forEach(function (p) { add(ul, el("li", null, p)); }); add(panel, ul); }
    add(box, panel);
    box.scrollIntoView({ block: "nearest" });
  }

  $("deal-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    clear($("problems"));
    api("POST", "api/assess", readForm()).then(function (a) {
      lastAdvice = a;
      var box = $("advice"); clear(box);
      drawAdvice(box, a, null);
      flash("", "");
    }).catch(function (e) { lastAdvice = null; clear($("advice")); showProblems(e); });
  });

  $("save-memo").addEventListener("click", function () {
    clear($("problems"));
    api("POST", "api/memo", readForm()).then(function (m) {
      lastAdvice = m.advice;
      var box = $("advice"); clear(box); drawAdvice(box, m.advice, m);
      flash("Saved as memo " + m.id + ". It keeps today's rating and policy.", "ok");
      return load();
    }).catch(showProblems);
  });

  $("print-advice").addEventListener("click", function () {
    if (!lastAdvice || $("advice").querySelector(".stale")) { flash("Assess the current form first, then print.", "bad"); return; }
    document.body.classList.add("printing-advice");
    window.print();
    document.body.classList.remove("printing-advice");
  });

  $("deal-form").addEventListener("reset", function () {
    setTimeout(function () { lastAdvice = null; clear($("advice")); clear($("problems")); syncForm(); countryNote(); }, 0);
  });
  $("deal-form").addEventListener("input", markStale);
  $("deal-form").addEventListener("change", function (ev) {
    if (ev.target.id === "d-country") countryNote();
    if (ev.target.id === "d-market" || ev.target.id === "d-cover" || ev.target.id === "d-haslc" || ev.target.id === "d-kind") syncForm();
    markStale();
  });

  // ---------- drawing the advice ----------
  var basisLabel = { "law": "Law", "ucp600": "UCP 600", "convention": "This tool's convention", "your-input": "From your figures" };
  function basisChip(b) { return el("span", "basis " + b, basisLabel[b] || b); }

  function findingList(title, items, cls) {
    if (!items || !items.length) return null;
    var box = el("div", "findings " + cls);
    add(box, el("h3", null, title));
    var ul = el("ul");
    items.forEach(function (f) {
      var li = el("li");
      add(li, basisChip(f.basis), document.createTextNode(" " + f.text));
      if (f.source) add(li, el("span", "src", f.source));
      add(ul, li);
    });
    return add(box, ul);
  }

  function dl(rows) {
    var d = el("dl", "facts");
    rows.forEach(function (r) { if (r) { var w = el("div"); add(w, el("dt", null, r[0]), el("dd", r[2] || null, r[1])); add(d, w); } });
    return d;
  }

  function drawAdvice(box, a, memo) {
    var v = el("div", "verdict " + (a.fixFirst ? "no" : "yes"));
    add(v, el("div", "k", memo ? "Memo " + memo.id + " · saved " + new Date(memo.recordedAt).toLocaleString() : "Assessed on " + a.today));
    if (a.fixFirst) {
      add(v, el("div", "v", "Fix " + a.blockers.length + " thing" + (a.blockers.length === 1 ? "" : "s") + " before you agree terms"));
      add(v, el("div", "sub", "Then: " + a.recommendedLabel + " is the riskiest method your limits allow."));
    } else {
      add(v, el("div", "v", a.recommendedLabel));
      add(v, el("div", "sub", "The riskiest method every limit below allows. A safer one is always open to you."));
    }
    add(v, el("p", "caveat", "Your figures, your country table and this tool's editable policy decide this answer. It is not credit or legal advice and does not make the deal compliant with anything."));
    add(box, v);

    add(box, findingList("Fix these first", a.blockers, "block"));
    add(box, findingList("Check these", a.warnings, "warn"));

    var lim = el("div", "limits");
    add(lim, el("h3", null, "The limits, and which one decides"));
    a.ceilings.forEach(function (c) {
      var card = el("div", "limit" + (c.binding ? " binding" : ""));
      var head = el("div", "lh");
      add(head, el("span", "lf", c.factor), el("span", "la", "allows at most: " + c.label), basisChip(c.basis));
      if (c.binding) add(head, el("span", "decides", "decides"));
      add(card, head, el("p", "lw", c.why));
      if (c.source) add(card, el("span", "src", c.source));
      add(lim, card);
    });
    add(box, lim);

    var ex = a.exposure, xb = el("div", "box");
    add(xb, el("h3", null, "Money at risk"));
    add(xb, dl([
      ["This order", ex.order.text], ["Already owed", ex.already.text], ["Total at risk", ex.total.text],
      ["Insured part counted", ex.covered.text], ["Uninsured", ex.uninsured.text, ex.exceeds ? "bad" : ""],
      ["Most you could lose", ex.affordable.text]
    ]));
    add(xb, el("p", "working", ex.working));
    add(box, xb);

    if (a.partAdvance) {
      var pb = el("div", "box");
      add(pb, el("h3", null, "Suggested part advance"));
      add(pb, dl([["Advance (" + a.partAdvance.percent + ", rounded up)", a.partAdvance.advance.text], ["Balance", a.partAdvance.balance.text], ["Balance by", a.partAdvance.balanceBy]]));
      add(box, pb);
    }

    if (a.realisation) {
      var r = a.realisation, rb = el("div", "box");
      add(rb, el("h3", null, "FEMA realisation check"));
      add(rb, dl([
        ["From the " + r.startLabel, r.start],
        r.period.held ? ["Period", r.period.months + " months · " + r.period.rule + (r.period.secondary ? " (secondary source)" : "")] : ["Period", "not held by this tool"],
        ["Deadline" + (r.extended ? " (your bank's extension)" : ""), r.deadline || "not worked out"],
        ["Buyer would pay on", r.due, r.breach ? "bad" : ""],
        r.deadline ? ["Longest tenor that fits", r.maxCreditDays + " days"] : null
      ]));
      if (r.period.source) add(rb, el("span", "src", r.period.source));
      add(box, rb);
    }

    if (a.lc) {
      var l = a.lc, lb = el("div", "box");
      add(lb, el("h3", null, "Draft LC against what you can do" + (l.workable ? "" : ": not workable as drafted")));
      add(lb, dl([
        ["Latest shipment", l.terms.latestShipment || "not stated"], ["Expiry", l.terms.expiry || "not stated"],
        ["Presentation period", l.terms.presentationDays + " days" + (l.terms.defaultPeriod ? " (UCP 600 art. 14(c) default)" : "")],
        ["Last day to present", l.presentBy], ["Your documents ready", l.docsReady, l.spareDays < 0 ? "bad" : ""],
        ["Spare days", String(l.spareDays), l.spareDays <= 3 ? "bad" : ""]
      ]));
      add(box, lb);
    }

    add(box, findingList("Safeguards", a.safeguards, "guard"));
    if (memo) add(box, el("p", "note", "Judged under the policy saved with this memo, and the country row as it stood then: " + (a.countryText || "")));
  }

  // ---------- countries ----------
  function drawCountries() {
    var list = $("country-list"); clear(list);
    if (!state.countries.length) { add(list, el("p", "empty", "No countries yet. Add each buyer country with its rating and where you read it.")); return; }
    var today = state.today;
    state.countries.forEach(function (c) {
      var card = el("div", "ccard");
      var h = el("div", "ch");
      add(h, el("strong", null, c.name + " (" + c.code + ")"), el("span", "cr", ratingText(c)));
      if (c.restricted) add(h, el("span", "chip red", "restricted"));
      add(card, h);
      if (c.source) add(card, el("p", "cs", "From " + c.source + ", read on " + c.asOf + (ageDays(c.asOf, today) > state.policy.staleDays ? ". Older than " + state.policy.staleDays + " days: check the current list." : "")));
      if (c.note) add(card, el("p", "cs", c.note));
      var acts = el("div", "acts");
      var e = el("button", "mini", "Edit"); e.type = "button"; e.addEventListener("click", function () { editCountry(c); });
      var d = el("button", "mini danger", "Delete"); d.type = "button"; d.setAttribute("aria-label", "Delete " + c.name);
      d.addEventListener("click", function () {
        if (!window.confirm("Delete " + c.name + " from your table? Saved memos keep their own copy.")) return;
        api("DELETE", "api/country?code=" + encodeURIComponent(c.code)).then(function () { flash(c.name + " deleted.", "ok"); return load(); }).catch(function (er) { flash(er.message, "bad"); });
      });
      add(acts, e, d); add(card, acts); add(list, card);
    });
  }

  function ageDays(from, to) {
    if (!from || !to) return 0;
    return Math.round((Date.parse(to + "T12:00:00Z") - Date.parse(from + "T12:00:00Z")) / 86400000);
  }

  function editCountry(c) {
    $("c-code").value = c.code; $("c-name").value = c.name;
    $("c-rating").value = c.highIncome ? "hi" : c.rated ? String(c.rating) : "";
    $("c-asof").value = c.asOf || ""; $("c-source").value = c.source || "";
    $("c-restricted").checked = !!c.restricted; $("c-note").value = c.note || "";
    $("c-code").focus();
  }

  $("country-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var r = $("c-rating").value;
    var body = {
      code: $("c-code").value, name: $("c-name").value,
      rated: r !== "" && r !== "hi", rating: r !== "" && r !== "hi" ? parseInt(r, 10) : 0, highIncome: r === "hi",
      source: $("c-source").value, asOf: $("c-asof").value, restricted: $("c-restricted").checked, note: $("c-note").value
    };
    var out = $("country-result"); clear(out);
    api("PUT", "api/country", body).then(function (res) {
      var box = el("div", "box");
      add(box, el("p", null, (res.updated ? "Updated " : "Added ") + res.country.name + " (" + res.country.code + "): " + ratingText(res.country) + "."));
      if (res.lookAlikes.length) add(box, el("p", "warnline", "Possibly the same country typed another way: " + res.lookAlikes.join(", ") + ". If so, delete one."));
      if (res.oldMemos.length) add(box, el("p", "warnline", "Memo" + (res.oldMemos.length > 1 ? "s " : " ") + res.oldMemos.join(", ") + " were judged on the old rating and keep it. Assess those deals again to see today's answer."));
      add(out, box);
      $("country-form").reset();
      return load();
    }).catch(function (e) { add(out, el("p", "warnline bad", e.message)); });
  });

  // ---------- memos ----------
  function drawMemos() {
    var list = $("memo-list"); clear(list); clear($("memo-view"));
    if (!state.memos.length) { add(list, el("p", "empty", "No memos yet. Assess a deal and press Save as a memo.")); return; }
    state.memos.slice().reverse().forEach(function (m) {
      var card = el("div", "ccard");
      var h = el("div", "ch");
      add(h, el("strong", null, "Memo " + m.id + " · " + (m.deal.buyer || "unnamed buyer")), el("span", "cr", m.advice.fixFirst ? "fix first, then " + m.advice.recommendedLabel : m.advice.recommendedLabel));
      add(card, h, el("p", "cs", (m.advice.countryText || "") + " · " + m.advice.exposure.order.text + " · saved " + new Date(m.recordedAt).toLocaleString()));
      var acts = el("div", "acts");
      var v = el("button", "mini", "Open"); v.type = "button";
      v.addEventListener("click", function () { var box = $("memo-view"); clear(box); drawAdvice(box, m.advice, m); var p = el("button", "btn ghost", "Print this memo"); p.type = "button"; p.addEventListener("click", function () { document.body.classList.add("printing-memo"); window.print(); document.body.classList.remove("printing-memo"); }); add(box, add(el("div", "btnrow"), p)); box.scrollIntoView({ block: "start" }); });
      var d = el("button", "mini danger", "Delete"); d.type = "button"; d.setAttribute("aria-label", "Delete memo " + m.id);
      d.addEventListener("click", function () {
        if (!window.confirm("Delete memo " + m.id + "?")) return;
        api("DELETE", "api/memo?id=" + m.id).then(function () { flash("Memo " + m.id + " deleted.", "ok"); return load(); }).catch(function (er) { flash(er.message, "bad"); });
      });
      add(acts, v, d); add(card, acts); add(list, card);
    });
  }

  // ---------- policy ----------
  var ratingNames = ["OECD 0 (and high income)", "OECD 1", "OECD 2", "OECD 3", "OECD 4", "OECD 5", "OECD 6", "OECD 7", "No rating / not in table"];
  function drawPolicy(p) {
    var box = $("policy-ceilings"); clear(box);
    ratingNames.forEach(function (name, i) {
      var f = el("div", "field");
      var lab = el("label", null, name); lab.htmlFor = "p-ceil-" + i;
      var sel = el("select"); sel.id = "p-ceil-" + i;
      state.methods.forEach(function (m) { add(sel, opt(m.code, m.label)); });
      sel.value = p.countryCeiling[i];
      add(f, lab, sel); add(box, f);
    });
    $("p-repeat").value = p.repeatOrders;
    $("p-adv").value = String(p.partAdvanceBP / 100);
    $("p-stale").value = p.staleDays;
  }

  function percentToBP(raw) {
    var s = String(raw).trim();
    if (!/^\d{1,3}(\.\d{1,2})?$/.test(s)) return NaN;
    var parts = s.split("."), frac = (parts[1] || "") + "00";
    return parseInt(parts[0], 10) * 100 + parseInt(frac.slice(0, 2), 10);
  }

  $("policy-save").addEventListener("click", function () {
    var bp = percentToBP($("p-adv").value);
    if (isNaN(bp) || bp > 10000) { flash("The part advance must be a percentage from 0 to 100, with at most two decimals.", "bad"); return; }
    var body = { countryCeiling: [], repeatOrders: parseInt($("p-repeat").value, 10), partAdvanceBP: bp, staleDays: parseInt($("p-stale").value, 10) };
    for (var i = 0; i < 9; i++) body.countryCeiling.push($("p-ceil-" + i).value);
    api("PUT", "api/policy", body).then(function () { flash("Policy saved. Earlier memos keep the policy they were judged under.", "ok"); markStale(); return load(); })
      .catch(function (e) { flash(e.message, "bad"); });
  });
  $("policy-reset").addEventListener("click", function () { drawPolicy(state.defaultPolicy); flash("The starting convention is in the form. Press Save the policy to keep it.", ""); });

  syncForm();
  load();
})();
