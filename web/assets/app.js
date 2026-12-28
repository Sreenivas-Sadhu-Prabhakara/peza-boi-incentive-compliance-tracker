/* PEZA/BOI Incentive & Compliance Tracker: the local interface.
 *
 * Every rule and every sum lives in the Go package behind /api. This file
 * reads the answers and draws them; it works nothing out for itself. All text
 * goes into the page with textContent, never innerHTML, and no style
 * attribute is ever set, so the strict CSP holds. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function add(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (method !== "GET") {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body === undefined ? {} : body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " with no readable answer"); });
    });
  }

  function group3(digits) { return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ","); }
  function php(c) {
    var neg = c < 0; if (neg) c = -c;
    var cents = String(c % 100); if (cents.length < 2) cents = "0" + cents;
    return (neg ? "-" : "") + "PHP " + group3(String(Math.floor(c / 100))) + "." + cents;
  }
  function pct(h) { var r = String(h % 100); if (r.length < 2) r = "0" + r; return Math.floor(h / 100) + "." + r + "%"; }
  function norm(s) { return String(s).toLowerCase().replace(/[^a-z0-9]/g, ""); }

  function chip(text, tone) { return el("span", "chip" + (tone ? " " + tone : ""), text); }
  function dl(pairs) {
    var list = el("dl");
    pairs.forEach(function (p) {
      if (p[1] === undefined || p[1] === null || p[1] === "") return;
      var d = el("div"); add(d, el("dt", null, p[0]), el("dd", null, p[1])); list.appendChild(d);
    });
    return list;
  }
  function empty(text) { return el("p", "empty", text); }
  function option(select, value, label) { var o = el("option", null, label); o.value = value; select.appendChild(o); }

  /* ---------- state ---------- */

  var state = null;
  var autoAsOf = true;   // follow today until the user picks a date

  function load() {
    var asOf = byId("asof").value;
    var q = (!autoAsOf && asOf) ? "?asOf=" + encodeURIComponent(asOf) : "";
    return api("GET", "api/state" + q).then(function (s) {
      state = s;
      if (autoAsOf) byId("asof").value = s.today;
      render();
    }).catch(fail);
  }

  function after(promise, okText) {
    return promise.then(function (out) { flash(okText, "ok"); return load().then(function () { return out; }); }).catch(function (e) { fail(e); return null; });
  }

  /* ---------- tabs ---------- */

  var tabs = document.querySelectorAll("[data-tab]");
  Array.prototype.forEach.call(tabs, function (b) {
    b.addEventListener("click", function () {
      Array.prototype.forEach.call(tabs, function (o) {
        var on = o === b;
        o.setAttribute("aria-pressed", on ? "true" : "false");
        byId("panel-" + o.getAttribute("data-tab")).hidden = !on;
      });
    });
  });

  /* ---------- render ---------- */

  function render() {
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
    var e = state.enterprise;
    byId("who-for").textContent = e.name ? e.name + (e.registration ? " · " + e.registration : "") : "Enterprise not named yet: add it under Rules & settings.";
    byId("biz-name").value = e.name; byId("biz-reg").value = e.registration;
    renderOverview(); renderIncentives(); renderShare(); renderReports(); renderRules();
  }

  var occTone = { "overdue": "red", "filed-late": "amber", "due-soon": "amber", "filed": "green", "upcoming": "" };
  var occText = { "overdue": "overdue", "filed-late": "filed late", "due-soon": "due soon", "filed": "filed on time", "upcoming": "upcoming" };
  var projTone = { "ending-soon": "amber", "in-period": "green", "between": "red", "ended": "", "not-started": "" };
  var projText = { "ending-soon": "ending soon", "in-period": "in period", "between": "nothing recorded", "ended": "ended", "not-started": "not started" };
  var shareTone = { "met": "green", "below": "red", "ytd-below": "amber", "ytd-at-or-above": "", "no-figures": "", "before-rule": "" };
  var shareText = { "met": "met", "below": "below", "ytd-below": "year to date: below", "ytd-at-or-above": "year to date: at or above", "no-figures": "no figures", "before-rule": "not judged" };

  function daysText(o) {
    if (o.status === "overdue") return (-o.days) + " day(s) overdue";
    if (o.status === "filed-late") return "filed " + o.days + " day(s) after " + o.judgedDue;
    if (o.status === "filed") return "filed " + o.filing.filedOn;
    if (o.days === 0) return "due today";
    return "due in " + o.days + " day(s)";
  }
  function periodText(o) { return o.periodStart ? o.periodStart + " to " + o.periodEnd : "one-time"; }

  function renderOverview() {
    var s = state.summary;
    byId("ov-date").textContent = s.asOf;
    var d = byId("ov-draft"); clear(d);
    if (s.draft) {
      var box = add(el("div", "draft"), el("strong", null, "DRAFT"),
        el("span", null, " The following statutory figures have not been confirmed by you against the current rule (Rules & settings):"));
      var ul = el("ul"); s.unconfirmed.forEach(function (u) { ul.appendChild(el("li", null, u)); }); box.appendChild(ul);
      d.appendChild(box);
    }

    var p = byId("ov-projects"); clear(p);
    if (!s.projects.length) p.appendChild(empty(s.projectNote));
    s.projects.forEach(function (g) { p.appendChild(projectCard(g, false)); });

    var sh = byId("ov-share"); clear(sh);
    sh.appendChild(shareCard(s.thisYear)); sh.appendChild(shareCard(s.lastYear));

    var b = byId("ov-benefits"); clear(b);
    var tone = s.benefits.status === "kept" ? "yes" : s.benefits.status === "lost" ? "no" : "";
    var v = el("div", "verdict " + tone);
    add(v, el("div", "v", s.benefits.year + ": " + (s.benefits.status === "kept" ? "not disqualified by the export share" : s.benefits.status === "lost" ? "disqualified by the export share" : "not known")),
      el("p", null, s.benefits.verdict), el("p", null, s.benefits.certNote), el("p", "rule", s.benefits.rule));
    b.appendChild(v);

    var r = byId("ov-reports"); clear(r);
    if (s.reportNote) r.appendChild(empty(s.reportNote));
    s.attention.forEach(function (o) {
      var c = el("div", "record " + occTone[o.status]);
      add(c, add(el("div", "head"), el("span", "name", o.report), chip(occText[o.status], occTone[o.status]), el("span", "meta", o.agency)),
        dl([["Period", periodText(o)], ["Due", o.due], ["", daysText(o)], ["Checklist", o.items ? o.ticked.length + " of " + o.items + " ticked" : ""]]));
      r.appendChild(c);
    });

    var vi = byId("ov-viol"); clear(vi);
    if (!s.violations.length) {
      vi.appendChild(empty(state.reports.some(function (x) { return x.ipa; })
        ? "None among the IPA reports you set up, on your filing dates. Reports you have not set up are not counted."
        : "No report is marked as an IPA filing requirement, so nothing can be counted here."));
    }
    s.violations.forEach(function (x) {
      var c = el("div", "record " + (x.status === "overdue" ? "red" : "amber"));
      add(c, add(el("div", "head"), el("span", "name", "#" + x.rank + " " + x.occurrence), chip(x.status === "overdue" ? "missed" : "late", x.status === "overdue" ? "red" : "amber")),
        el("p", null, "Under Sec. 308, a " + ordinal(x.rank) + " violation carries: " + x.consequence + "."));
      vi.appendChild(c);
    });
    if (s.violations.length) {
      vi.appendChild(el("p", "note", "These are the IPA reports that are overdue or were filed after their due date, counted in due-date order. Whether the IPA treats each as a violation, and how it counts them, is for the IPA: this list exists so none is forgotten."));
    }
  }
  function ordinal(n) { return n === 1 ? "first" : n === 2 ? "second" : n === 3 ? "third" : n + "th"; }

  function projectCard(g, withActs) {
    var c = el("div", "record " + (projTone[g.state] || ""));
    add(c, add(el("div", "head"), el("span", "name", g.project), chip(projText[g.state], projTone[g.state]), el("span", "meta", g.agencies.join(", "))),
      el("p", null, g.summary));
    if (g.problems.length) {
      var ul = el("ul", "problems"); g.problems.forEach(function (x) { ul.appendChild(el("li", null, x)); }); c.appendChild(ul);
    }
    if (withActs) {
      g.periods.forEach(function (e) {
        var row = el("div", "record");
        add(row, add(el("div", "head"), el("span", "name", state.kinds[e.kind]), el("span", "meta", e.agency)),
          dl([["From", e.from], ["To", e.to], ["Reference", e.reference], ["Note", e.note]]));
        var acts = el("div", "acts");
        var ed = el("button", null, "Edit"); ed.type = "button"; ed.addEventListener("click", function () { editEntitlement(e); });
        var del = el("button", "danger", "Delete"); del.type = "button";
        del.addEventListener("click", function () {
          if (!window.confirm("Delete this " + e.kind + " period of " + e.project + "?")) return;
          after(api("DELETE", "api/entitlement?id=" + encodeURIComponent(e.id)), "Period deleted.");
        });
        add(acts, ed, del); row.appendChild(acts); c.appendChild(row);
      });
    }
    return c;
  }

  function shareCard(y) {
    var c = el("div", "record " + (shareTone[y.status] || ""));
    add(c, add(el("div", "head"), el("span", "name", String(y.year)), chip(shareText[y.status], shareTone[y.status]),
      el("span", "meta", y.months + " of 12 months entered")), el("p", null, y.verdict));
    if (y.total > 0) {
      c.appendChild(dl([["Export sales", php(y.export)], ["Domestic sales", php(y.domestic)], ["Total", php(y.total)],
        ["Export share (rounded down)", pct(y.shareFloor)], ["Needed", pct(y.thresholdBP)],
        ["More domestic sales possible", y.exportShortfall ? "" : php(y.domesticHeadroom)],
        ["More export needed", y.exportShortfall ? php(y.exportShortfall) : ""]]));
      if (y.status !== "before-rule") c.appendChild(el("p", "rule", "A shortfall in " + y.year + " affects " + y.affectsYear + ". " + y.rule));
    }
    if (y.months > 0 && y.months < 12) c.appendChild(el("p", "rule", "Missing: " + y.missing.join(", ")));
    return c;
  }

  /* ---------- incentives ---------- */

  function fillSelects() {
    var a = byId("ent-agency"), k = byId("ent-kind"), ra = byId("rep-agency");
    if (a.options.length) return;
    state.agencies.forEach(function (x) { option(a, x, x); option(ra, x, x); });
    option(ra, "BIR", "BIR");
    ["ITH", "SCIT", "EDR", "OTHER"].forEach(function (x) { option(k, x, state.kinds[x]); });
  }

  function renderIncentives() {
    fillSelects();
    var list = byId("ent-list"); clear(list);
    if (!state.summary.projects.length) list.appendChild(empty("No incentive periods recorded yet."));
    state.summary.projects.forEach(function (g) { list.appendChild(projectCard(g, true)); });

    var cl = byId("cert-list"); clear(cl);
    if (!state.certificates.length) cl.appendChild(empty("No DTI-EMB certificates recorded."));
    state.certificates.forEach(function (c) {
      var r = el("div", "record");
      add(r, add(el("div", "head"), el("span", "name", c.number)), dl([["Covers from", c.validFrom], ["Covers to", c.validTo], ["Note", c.note]]));
      var acts = el("div", "acts");
      var ed = el("button", null, "Edit"); ed.type = "button";
      ed.addEventListener("click", function () {
        byId("cert-id").value = c.id; byId("cert-number").value = c.number; byId("cert-from").value = c.validFrom;
        byId("cert-to").value = c.validTo; byId("cert-note").value = c.note; byId("cert-cancel").hidden = false; byId("cert-number").focus();
      });
      var del = el("button", "danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete certificate " + c.number + "?")) return;
        after(api("DELETE", "api/certificate?id=" + encodeURIComponent(c.id)), "Certificate deleted.");
      });
      add(acts, ed, del); r.appendChild(acts); cl.appendChild(r);
    });
  }

  function editEntitlement(e) {
    byId("ent-id").value = e.id; byId("ent-project").value = e.project; byId("ent-agency").value = e.agency;
    byId("ent-kind").value = e.kind; byId("ent-from").value = e.from; byId("ent-to").value = e.to;
    byId("ent-ref").value = e.reference; byId("ent-note").value = e.note;
    byId("ent-cancel").hidden = false; byId("ent-project").focus();
  }
  function resetEntitlement() { byId("ent-form").reset(); byId("ent-id").value = ""; byId("ent-cancel").hidden = true; }

  byId("ent-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    after(api("PUT", "api/entitlement", {
      id: byId("ent-id").value, project: byId("ent-project").value, agency: byId("ent-agency").value, kind: byId("ent-kind").value,
      from: byId("ent-from").value, to: byId("ent-to").value, reference: byId("ent-ref").value, note: byId("ent-note").value
    }), "Incentive period saved.").then(function (out) { if (out) resetEntitlement(); });
  });
  byId("ent-cancel").addEventListener("click", resetEntitlement);

  function resetCert() { byId("cert-form").reset(); byId("cert-id").value = ""; byId("cert-cancel").hidden = true; }
  byId("cert-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    after(api("PUT", "api/certificate", {
      id: byId("cert-id").value, number: byId("cert-number").value, validFrom: byId("cert-from").value,
      validTo: byId("cert-to").value, note: byId("cert-note").value
    }), "Certificate saved.").then(function (out) { if (out) resetCert(); });
  });
  byId("cert-cancel").addEventListener("click", resetCert);

  /* ---------- export share ---------- */

  function renderShare() {
    // only a month that has ended can be recorded
    var ty = +state.today.slice(0, 4), tm = +state.today.slice(5, 7) - 1;
    if (tm === 0) { ty -= 1; tm = 12; }
    byId("s-month").max = ty + "-" + (tm < 10 ? "0" + tm : tm);
    var tc = byId("threshold-changes"); clear(tc);
    if (state.summary.thresholdChanges.length) {
      var n = el("div", "note");
      n.appendChild(el("span", null, "The export share threshold has been changed, and every year below is judged against the figure in force now: "));
      n.appendChild(el("span", null, state.summary.thresholdChanges.map(function (c) { return pct(c.from) + " to " + pct(c.to) + " on " + c.recordedAt.slice(0, 10); }).join("; ") + "."));
      tc.appendChild(n);
    }
    var y = byId("years"); clear(y);
    state.years.forEach(function (ys) { y.appendChild(shareCard(ys)); });

    var log = byId("sales-log"); clear(log);
    if (!state.sales.length) log.appendChild(empty("No months entered yet."));
    state.sales.slice(0, 60).forEach(function (e) {
      var r = el("div", "record" + (e.withdrawn ? " amber" : ""));
      var tag = e.withdrawn ? "taken out" : e.supersedes ? "correction" : "entry";
      add(r, add(el("div", "head"), el("span", "name", e.month), chip(tag, e.withdrawn ? "amber" : ""), el("span", "meta", "#" + e.seq + (e.supersedes ? ", supersedes #" + e.supersedes : ""))),
        dl([["Export", e.withdrawn ? "" : php(e.export)], ["Domestic", e.withdrawn ? "" : php(e.domestic)], ["Reason", e.note], ["Recorded", e.recordedAt.replace("T", " ").slice(0, 16)]]));
      log.appendChild(r);
    });
    if (state.sales.length > 60) log.appendChild(el("p", "hint", (state.sales.length - 60) + " older entries are in the data file."));
  }

  byId("sales-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var withdraw = byId("s-withdraw").checked;
    after(api("POST", "api/sales", {
      month: byId("s-month").value, export: byId("s-export").value, domestic: byId("s-domestic").value,
      note: byId("s-note").value, withdraw: withdraw
    }), withdraw ? "Month taken out." : "Month recorded.").then(function (out) {
      if (!out) return;
      byId("s-export").value = ""; byId("s-domestic").value = ""; byId("s-note").value = ""; byId("s-withdraw").checked = false;
    });
  });

  /* ---------- reports ---------- */

  function syncReportForm() {
    var once = byId("rep-freq").value === "once";
    Array.prototype.forEach.call(document.querySelectorAll(".rep-periodic"), function (n) { n.hidden = once; });
    Array.prototype.forEach.call(document.querySelectorAll(".rep-once"), function (n) { n.hidden = !once; });
    var dom = byId("rep-duekind").value === "day-of-month";
    Array.prototype.forEach.call(document.querySelectorAll(".due-dom"), function (n) { n.hidden = !dom; });
    Array.prototype.forEach.call(document.querySelectorAll(".due-days"), function (n) { n.hidden = dom; });
  }
  byId("rep-freq").addEventListener("change", syncReportForm);
  byId("rep-duekind").addEventListener("change", syncReportForm);

  var editingItems = [];
  function editReport(rep) {
    editingItems = rep.items.slice();
    byId("rep-id").value = rep.id; byId("rep-name").value = rep.name; byId("rep-agency").value = rep.agency;
    byId("rep-ipa").checked = rep.ipa; byId("rep-freq").value = rep.frequency;
    byId("rep-first").value = rep.firstPeriodStart ? rep.firstPeriodStart.slice(0, 7) : "";
    byId("rep-ends").value = rep.endsOn; byId("rep-fixed").value = rep.fixedDue;
    byId("rep-duekind").value = rep.dueKind || "days-after";
    byId("rep-days").value = rep.dueDays; byId("rep-months").value = rep.dueMonths; byId("rep-day").value = rep.dueDay || 15;
    byId("rep-basis").value = rep.basis;
    byId("rep-items").value = rep.items.map(function (i) { return i.text; }).join("\n");
    byId("rep-cancel").hidden = false; syncReportForm(); byId("rep-name").focus();
  }
  function resetReport() { byId("rep-form").reset(); byId("rep-id").value = ""; editingItems = []; byId("rep-cancel").hidden = true; syncReportForm(); }
  byId("rep-cancel").addEventListener("click", resetReport);

  function intOf(id) { var v = byId(id).value.trim(); return /^\d+$/.test(v) ? parseInt(v, 10) : -1; }

  byId("rep-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    // keep the id of a checklist line whose text is unchanged, so its ticks survive an edit
    var items = byId("rep-items").value.split("\n").map(function (t) { return t.trim(); }).filter(Boolean).map(function (t) {
      var keep = editingItems.filter(function (i) { return norm(i.text) === norm(t); })[0];
      return { id: keep ? keep.id : "", text: t };
    });
    var first = byId("rep-first").value;
    after(api("PUT", "api/report", {
      id: byId("rep-id").value, name: byId("rep-name").value, agency: byId("rep-agency").value, ipa: byId("rep-ipa").checked,
      frequency: byId("rep-freq").value, firstPeriodStart: first ? first + "-01" : "", fixedDue: byId("rep-fixed").value,
      dueKind: byId("rep-duekind").value, dueDays: intOf("rep-days"), dueMonths: intOf("rep-months"), dueDay: intOf("rep-day"),
      endsOn: byId("rep-ends").value, basis: byId("rep-basis").value, items: items
    }), "Report saved.").then(function (out) {
      if (!out) return;
      resetReport();
      if (out.notices && out.notices.length) flash(out.notices.join(" "), "bad");
    });
  });

  function dueRuleText(rep) {
    if (rep.frequency === "once") return "once, due " + rep.fixedDue;
    var f = { monthly: "Monthly", quarterly: "Quarterly", semiannual: "Every six months", annual: "Annually" }[rep.frequency];
    var due = rep.dueKind === "days-after" ? rep.dueDays + " days after each period ends"
      : "day " + rep.dueDay + " of the " + (rep.dueMonths === 0 ? "same month the period ends" : "month " + rep.dueMonths + " month(s) after the period ends");
    return f + " from " + rep.firstPeriodStart + ", due " + due + (rep.endsOn ? "; not required after " + rep.endsOn : "");
  }

  function renderReports() {
    syncReportForm();
    var list = byId("rep-list"); clear(list);
    if (!state.reports.length) list.appendChild(empty("No reports set up. Until you set them up, nothing can show as due, which is not the same as having nothing to file."));
    state.reports.forEach(function (rep) {
      var r = el("div", "record");
      add(r, add(el("div", "head"), el("span", "name", rep.name), el("span", "meta", rep.agency + (rep.ipa ? " · IPA requirement" : ""))),
        dl([["Schedule", dueRuleText(rep)], ["Deadline from", rep.basis], ["Checklist", rep.items.length + " line(s)"]]));
      var acts = el("div", "acts");
      var ed = el("button", null, "Edit"); ed.type = "button"; ed.addEventListener("click", function () { editReport(rep); });
      var del = el("button", "danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete the report " + rep.name + "?")) return;
        after(api("DELETE", "api/report?id=" + encodeURIComponent(rep.id)), "Report deleted.");
      });
      add(acts, ed, del); r.appendChild(acts); list.appendChild(r);
    });

    var occ = byId("occ-list"); clear(occ);
    var onlyOpen = byId("occ-filter").value === "open";
    var shown = state.summary.occurrences.filter(function (o) { return !onlyOpen || !o.filing; });
    if (state.reports.length && !shown.length) occ.appendChild(empty(onlyOpen ? "Every period that has started is filed, on your filing dates." : "No period has started yet."));
    shown.slice().reverse().forEach(function (o) { occ.appendChild(occurrenceCard(o)); });
  }
  byId("occ-filter").addEventListener("change", function () { renderReports(); });

  function occurrenceCard(o) {
    var rep = state.reports.filter(function (r) { return r.id === o.reportId; })[0];
    var c = el("div", "record " + occTone[o.status]);
    add(c, add(el("div", "head"), el("span", "name", o.report), chip(occText[o.status], occTone[o.status]), el("span", "meta", o.agency)),
      dl([["Period", periodText(o)], ["Due", o.due], ["Judged against", o.judgedDue !== o.due ? o.judgedDue + " (the due date when the filing was recorded)" : ""],
        ["Status", daysText(o)], ["Reference", o.filing ? o.filing.reference : ""]]));
    if (rep && rep.items.length) {
      var ul = el("ul", "ticks");
      rep.items.forEach(function (it) {
        var li = el("li"), lab = el("label"), box = el("input");
        box.type = "checkbox"; box.checked = o.ticked.indexOf(it.id) >= 0;
        box.addEventListener("change", function () {
          api("PUT", "api/tick", { reportId: o.reportId, periodKey: o.periodKey, itemId: it.id, on: box.checked }).then(load, fail);
        });
        add(lab, box, el("span", null, it.text)); li.appendChild(lab); ul.appendChild(li);
      });
      c.appendChild(ul);
    }
    var form = el("div", "filing");
    var idp = "f-" + o.reportId + "-" + o.periodKey;
    function fld(label, input) { var f = el("div", "field"), l = el("label", null, label); l.htmlFor = input.id; add(f, l, input); return f; }
    var on = el("input"); on.type = "date"; on.id = idp + "-on"; on.max = state.today;
    var ref = el("input"); ref.type = "text"; ref.id = idp + "-ref"; ref.maxLength = 200;
    var note = el("input"); note.type = "text"; note.id = idp + "-note"; note.maxLength = 300;
    var save = el("button", null, o.filing ? "Record correction" : "Record filing"); save.type = "button";
    save.addEventListener("click", function () {
      after(api("POST", "api/filing", { reportId: o.reportId, periodKey: o.periodKey, filedOn: on.value, reference: ref.value, note: note.value, withdraw: false }), "Filing recorded.");
    });
    add(form, fld("Filed on", on), fld("Acknowledgement or reference", ref), fld(o.filing ? "Reason for the correction" : "Note", note), save);
    c.appendChild(form);
    if (o.filing) {
      var acts = el("div", "acts"), wd = el("button", "danger", "Withdraw this filing"); wd.type = "button";
      wd.addEventListener("click", function () {
        var why = window.prompt("Why is this filing being withdrawn (for example, the agency rejected it)?");
        if (!why) return;
        after(api("POST", "api/filing", { reportId: o.reportId, periodKey: o.periodKey, filedOn: "", reference: "", note: why, withdraw: true }), "Filing withdrawn.");
      });
      acts.appendChild(wd); c.appendChild(acts);
    }
    if (o.history.length) {
      var h = el("ul", "history");
      o.history.forEach(function (f) {
        h.appendChild(el("li", null, "#" + f.seq + " " + (f.withdrawn ? "withdrawn" : "filed " + f.filedOn) + ", due then " + f.dueOn +
          (f.items ? ", " + f.ticked + " of " + f.items + " checklist lines ticked" : "") + (f.note ? ", " + f.note : "") + " (recorded " + f.recordedAt.slice(0, 10) + ")"));
      });
      c.appendChild(h);
    }
    return c;
  }

  /* ---------- rules ---------- */

  function shownValue(p) {
    if (p.unit === "bp") { var r = String(p.value % 100); if (r.length < 2) r = "0" + r; return Math.floor(p.value / 100) + "." + r; }
    if (p.unit === "centavos") return php(p.value).replace("PHP ", "");
    return String(p.value);
  }
  var unitText = { bp: "%", centavos: "PHP", count: "", days: "days" };

  function renderRules() {
    var box = byId("params"); clear(box);
    state.params.forEach(function (p) {
      var r = el("div", "record " + (p.statutory ? (p.confirmed ? "green" : "red") : ""));
      add(r, add(el("div", "head"), el("span", "name", p.label), p.statutory ? chip(p.confirmed ? "confirmed by you" : "not confirmed", p.confirmed ? "green" : "red") : chip("tool setting")),
        el("p", "rule", p.rule));
      if (p.source) {
        var src = el("p", "rule"); src.appendChild(el("span", null, "Source: "));
        var a = el("a", null, p.source); a.href = p.source; a.rel = "noreferrer"; src.appendChild(a);
        src.appendChild(el("span", null, ". In force from " + p.effective + "; " + p.checked + "."));
        r.appendChild(src);
      }
      var row = el("div", "param-row");
      var lab = el("label", "sr", "Value for " + p.label + " (" + (unitText[p.unit] || "number") + ")");
      var inp = el("input"); inp.type = "text"; inp.id = "p-" + p.key; inp.value = shownValue(p); lab.htmlFor = inp.id;
      var cl = el("label", "check"), cb = el("input"); cb.type = "checkbox"; cb.checked = p.confirmed;
      add(cl, cb, el("span", null, p.statutory ? "I have checked this against the current rule" : "Confirmed"));
      if (!p.statutory) cl.hidden = true;
      var save = el("button", "mini", "Save"); save.type = "button";
      save.addEventListener("click", function () {
        after(api("PUT", "api/param", { key: p.key, value: inp.value, confirmed: cb.checked }), "Saved.");
      });
      // the unit is shown, not only read out: "0.7" typed for 70% must look wrong
      var withUnit = add(el("div", "with-unit"), inp, unitText[p.unit] ? el("span", "unit", unitText[p.unit]) : null);
      add(row, withUnit, cl, save);
      add(r, lab, row);
      box.appendChild(r);
    });
    var log = byId("param-log"); clear(log);
    if (!state.paramLog.length) log.appendChild(empty("No figure has been changed from the one the tool ships with."));
    state.paramLog.slice().reverse().forEach(function (c) {
      var p = state.params.filter(function (x) { return x.key === c.key; })[0];
      var from = shownValue({ unit: p.unit, value: c.from }), to = shownValue({ unit: p.unit, value: c.to });
      log.appendChild(el("p", "rule", c.recordedAt.replace("T", " ").slice(0, 16) + ": " + p.label + " changed from " + from + " to " + to + " " + (unitText[p.unit] || "")));
    });
  }

  byId("ent-details").addEventListener("submit", function (ev) {
    ev.preventDefault();
    after(api("PUT", "api/enterprise", { name: byId("biz-name").value, registration: byId("biz-reg").value }), "Enterprise saved.");
  });

  /* ---------- as-of, print, start ---------- */

  byId("asof").addEventListener("change", function () { autoAsOf = !byId("asof").value; load(); });
  byId("print").addEventListener("click", function () { window.print(); });
  // A page left open overnight must not keep offering yesterday as today.
  window.addEventListener("focus", function () {
    if (!state || !autoAsOf) return;
    var n = new Date(), m = String(n.getMonth() + 1), d = String(n.getDate());
    var today = n.getFullYear() + "-" + (m.length < 2 ? "0" + m : m) + "-" + (d.length < 2 ? "0" + d : d);
    if (today !== state.today) load();
  });

  load();
})();
