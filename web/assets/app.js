/* Export-of-Services GST & LUT Helper — the local interface.
 *
 * It talks only to this binary, on the same origin. Two rules hold throughout:
 * no money arithmetic happens here, because the only number JavaScript has is a
 * float — amounts arrive with their text already rendered and leave as text for
 * the server to parse into paise or cents; and nothing is written into the page
 * with innerHTML, so a client name with an angle bracket in it stays a client
 * name. */
(function () {
  "use strict";

  var state = null;   // /api/state
  var board = null;   // /api/board
  var lut = null;     // /api/lut
  var detail = null;  // the invoice open under the board
  var invoiceConditions = {};
  var testConditions = {};
  var editing = "";   // the invoice number the form is editing

  // ---------- small DOM helpers ----------

  function $(id) { return document.getElementById(id); }

  function el(tag, cls, text) {
    var node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node && node.firstChild) node.removeChild(node.firstChild); }

  function td(row, text, cls) {
    var cell = el("td", cls, text);
    row.appendChild(cell);
    return cell;
  }

  // On a phone each row is stacked, so every cell carries its column's name.
  function labelCells(table) {
    var names = Array.prototype.map.call(table.tHead.rows[0].cells, function (th) { return th.textContent; });
    Array.prototype.forEach.call(table.tBodies[0].rows, function (tr) {
      Array.prototype.forEach.call(tr.cells, function (cell, i) { cell.setAttribute("data-label", names[i]); });
    });
  }

  function flash(message, level) {
    var node = $("flash");
    node.textContent = message;
    node.setAttribute("data-level", level || "");
    node.hidden = !message;
  }

  // ---------- talking to the binary ----------

  function get(url) {
    return fetch(url, { headers: { "Accept": "application/json" } }).then(readBody);
  }

  function send(method, url, body) {
    var options = { method: method, headers: { "Accept": "application/json" } };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(url, options).then(readBody);
  }

  function sendText(url, text) {
    return fetch(url, { method: "POST", headers: { "Content-Type": "text/csv" }, body: text }).then(readBody);
  }

  function readBody(response) {
    return response.json().then(function (data) {
      if (!response.ok) throw new Error(data && data.error ? data.error : "something went wrong");
      return data;
    }, function () {
      throw new Error("the tool answered with something this page could not read");
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  // ---------- the date and year the whole page is answering for ----------

  function asOf() { return $("asof").value || (state ? state.today : ""); }
  function query(extra) {
    var q = "?asOf=" + encodeURIComponent(asOf());
    return extra ? q + extra : q;
  }
  function chosenYear() { return $("fy-pick").value || (state ? String(state.currentYear.value) : ""); }

  // ---------- loading ----------

  function loadState() {
    return get("/api/state").then(function (data) {
      state = data;
      if (!$("asof").value) $("asof").value = state.today;
      fillYearPicker();
      renderRegistration();
      renderSettings();
      renderInvoiceTable();
      renderReceipts();
      renderPickers();
      $("data-file").textContent = state.dataFile;
      $("data-file-full").textContent = state.dataFile;
    });
  }

  function loadBoard() {
    return get("/api/board" + query()).then(function (data) {
      board = data;
      renderBoard();
    });
  }

  function loadLUT() {
    return get("/api/lut" + query("&fy=" + encodeURIComponent(chosenYear()))).then(function (data) {
      lut = data;
      renderLUT();
    });
  }

  function loadWorksheet() {
    var view = $("ws-view").value;
    if (view === "year") {
      return get("/api/year" + query("&fy=" + encodeURIComponent(chosenYear()))).then(renderYear);
    }
    var period = $("ws-period").value;
    return get("/api/worksheet" + query(period ? "&period=" + encodeURIComponent(period) : "")).then(renderWorksheet);
  }

  function reload() {
    flash("");
    return loadState().then(loadBoard).then(loadLUT).then(loadWorksheet).catch(fail);
  }

  function fillYearPicker() {
    var pick = $("fy-pick");
    var chosen = pick.value;
    clear(pick);
    var years = state.financialYears.slice();
    var seen = false;
    years.forEach(function (y) { if (y.value === state.currentYear.value) seen = true; });
    if (!seen) years.unshift(state.currentYear);
    // Next year is always offered: furnishing it early is the whole point of
    // the reminder.
    var next = { value: state.currentYear.value + 1, label: nextLabel(state.currentYear) };
    years.unshift(next);
    years.forEach(function (y) {
      var option = el("option", null, y.label);
      option.value = String(y.value);
      pick.appendChild(option);
    });
    pick.value = chosen || String(state.currentYear.value);
    if (!pick.value) pick.value = String(state.currentYear.value);
  }

  function nextLabel(current) {
    var start = current.value + 1;
    var end = (start + 1) % 100;
    return start + "-" + (end < 10 ? "0" + end : String(end));
  }

  // ---------- the board ----------

  var stageColour = {
    "realised": "green", "open": "green", "watch": "amber", "due-soon": "amber",
    "fema-overdue": "red", "rule96a-overdue": "red", "not-export": "red"
  };

  function renderBoard() {
    if (!board) return;
    renderLUTBanner();
    renderStaleFEMA($("board-stale"));
    renderEDF();

    var counts = board.counts;
    var strip = $("board-counts");
    clear(strip);
    [
      ["red", counts.rule96AOverdue, "past rule 96A"],
      ["red", counts.notExport, "not an export"],
      ["amber", counts.femaOverdue, "past FEMA"],
      ["amber", counts.dueSoon + counts.watch, "to chase"],
      ["green", counts.realised, "realised"],
      ["red", counts.noCover, "no LUT cover"],
      ["grey", counts.total, "invoices"]
    ].forEach(function (c) {
      var box = el("div", "c " + c[0]);
      box.appendChild(el("div", "n", c[1]));
      box.appendChild(el("div", "l", c[2]));
      strip.appendChild(box);
    });

    var body = $("board-table").tBodies[0];
    clear(body);
    board.rows.forEach(function (row) {
      var tr = el("tr", "clickable");
      var stage = td(tr, "");
      stage.appendChild(el("span", "chip " + (stageColour[row.stage] || ""), row.stageLabel));
      td(tr, row.invoice, "mono").appendChild(el("span", "sub2", row.date));
      td(tr, row.client);
      td(tr, row.expected.text, "num");
      td(tr, row.realised.text, "num").appendChild(el("span", "sub2", row.realisedPercent + "%"));
      var gst = td(tr, row.rule96ADue, "mono");
      if (row.femaShorter && row.rule96ADue === row.femaDue) gst.appendChild(el("span", "sub2", "not confirmed"));
      var fema = td(tr, row.femaDue, "mono");
      if (row.femaShorter) fema.appendChild(el("span", "sub2", "not confirmed"));
      td(tr, row.daysToEarliest, "num");
      td(tr, coverWord(row.cover.status), "mono");
      td(tr, row.eligibility.verdict, "mono");
      if (row.stage === "rule96a-overdue" || row.stage === "not-export") tr.className += " gone";
      tr.addEventListener("click", function () {
        openDetail(row.invoice).then(function () { $("board-detail").scrollIntoView(); });
      });
      body.appendChild(tr);
    });
    labelCells($("board-table"));
    $("board-empty").hidden = board.rows.length > 0;

    var totals = $("totals-table").tBodies[0];
    clear(totals);
    board.totals.forEach(function (t) {
      var tr = el("tr");
      td(tr, t.currency, "mono");
      td(tr, t.invoices, "num");
      td(tr, t.expected.text, "num");
      td(tr, t.realised.text, "num");
      td(tr, t.outstanding.text, "num");
      td(tr, t.overdue.text, "num");
      td(tr, t.unmapped.text, "num");
      totals.appendChild(tr);
    });

    labelCells($("totals-table"));
    $("dl-board").href = "/api/board.csv" + query();
    if (detail) openDetail(detail);
  }

  // A FEMA period this tool used to ship may still be saved. Say so, name the
  // invoices it moves, and change it only when the button is pressed.
  function renderStaleFEMA(host) {
    clear(host);
    var stale = state.staleFema;
    if (!stale) return;
    var panel = el("div", "verdict warn");
    panel.appendChild(el("div", "k", "Saved setting out of date"));
    panel.appendChild(el("div", "v", "FEMA period, " + state.settings.femaMonths + " months"));
    panel.appendChild(el("div", "sub", stale.text));
    if (stale.changes.length) {
      var list = el("ul");
      stale.changes.forEach(function (line) { list.appendChild(el("li", null, line)); });
      panel.appendChild(list);
    }
    var row = el("div", "btnrow");
    var take = el("button", "btn primary", "Go by invoice date instead");
    take.type = "button";
    take.addEventListener("click", function () {
      send("POST", "/api/settings/fema-by-date").then(reload).then(function () {
        flash("The FEMA period now goes by invoice date.", "ok");
      }).catch(fail);
    });
    row.appendChild(take);
    panel.appendChild(row);
    host.appendChild(panel);
  }

  function renderEDF() {
    var host = $("edf-list");
    clear(host);
    board.edf.forEach(function (month) {
      var box = el("div", "receipt " + (month.state === "done" ? "used" : "free"));
      var head = el("div", "head");
      head.appendChild(el("span", "ref", month.periodLabel));
      head.appendChild(el("span", "amt", month.stateLabel));
      head.appendChild(el("span", "who2", month.invoices + " invoice(s)"));
      box.appendChild(head);
      box.appendChild(el("p", "maps", month.text));
      var acts = el("div", "acts2");
      var button = el("button", null, month.state === "done" ? "Take the mark away" : "Mark as dealt with");
      button.type = "button";
      button.setAttribute("aria-label", button.textContent + ", " + month.periodLabel);
      button.addEventListener("click", function () {
        send("PUT", "/api/edf", { period: month.period, done: month.state !== "done" }).then(loadBoard).catch(fail);
      });
      acts.appendChild(button);
      box.appendChild(acts);
      host.appendChild(box);
    });
    $("edf-empty").hidden = board.edf.length > 0;
  }

  function coverWord(status) {
    if (status === "covered") return "covered";
    if (status === "with-tax") return "tax paid";
    if (status === "filed-after") return "filed after";
    return "none";
  }

  function renderLUTBanner() {
    var host = $("lut-banner");
    clear(host);
    var status = board.lutStatus;
    var tone = "yes";
    if (status.state === "missing" || status.state === "filed-later") tone = "no";
    if (status.state === "renewal-due" || status.state === "renewal-urgent") tone = "warn";
    if (status.uncoveredInvoices > 0) tone = "no";

    var panel = el("div", "verdict " + tone);
    panel.appendChild(el("div", "k", "Letter of Undertaking, " + status.yearLabel));
    panel.appendChild(el("div", "v", status.stateLabel));
    panel.appendChild(el("div", "sub", status.headline));
    if (status.actions.length) {
      var list = el("ul");
      status.actions.forEach(function (action) { list.appendChild(el("li", null, action)); });
      panel.appendChild(list);
    }
    host.appendChild(panel);
  }

  function openDetail(number) {
    detail = number;
    return get("/api/invoice" + query("&number=" + encodeURIComponent(number))).then(renderDetail).catch(fail);
  }

  function renderDetail(row) {
    var host = $("board-detail");
    clear(host);
    var panel = el("div", "detail");
    panel.appendChild(el("h3", null, row.invoice + " · " + row.client));
    panel.appendChild(el("p", "act", row.nextAction));

    var dl = el("dl");
    [
      ["Invoiced", row.expected.text],
      ["Received", row.realised.text + " (" + row.realisedPercent + "%)"],
      ["Outstanding", row.outstanding.text],
      ["Rupee value", row.inrText],
      ["Route", row.routeLabel],
      ["Rule 96A due", row.rule96ADue],
      ["Pay by, if it bites", row.rule96APayBy],
      ["FEMA due", row.femaDue]
    ].forEach(function (pair) {
      var box = el("div");
      box.appendChild(el("dt", null, pair[0]));
      box.appendChild(el("dd", null, pair[1]));
      dl.appendChild(box);
    });
    panel.appendChild(dl);

    panel.appendChild(el("p", "act", "Rule 96A: " + row.rule96ABasis));
    panel.appendChild(el("p", "act", "FEMA: " + row.femaBasis));
    panel.appendChild(el("p", "act", row.cover.note));

    if (row.receipts.length) {
      var maps = el("div", "maps");
      maps.appendChild(el("strong", null, "Received against it"));
      var list = el("ul");
      row.receipts.forEach(function (receipt) {
        var text = receipt.applied.text + " · " + receipt.ref + " · " + receipt.date;
        if (receipt.remitter) text += " · " + receipt.remitter;
        if (receipt.brcNumber) text += " · certificate " + receipt.brcNumber;
        list.appendChild(el("li", null, text));
      });
      maps.appendChild(list);
      panel.appendChild(maps);
    }

    if (row.flags.length) {
      var flags = el("ul", "flags");
      row.flags.forEach(function (text) { flags.appendChild(el("li", null, text)); });
      panel.appendChild(flags);
    }

    if (row.exposure) {
      var e = el("div", "exposure");
      e.appendChild(el("div", "k", "If rule 96A bites, as at " + asOf()));
      e.appendChild(el("div", "big", exposureLine(row.exposure)));
      e.appendChild(el("p", null, row.exposure.note));
      panel.appendChild(e);
    }

    if (row.eligibility.verdict !== "export") {
      var warn = el("p", "act", row.eligibility.headline);
      panel.appendChild(warn);
    }

    host.appendChild(panel);
  }

  function exposureLine(exposure) {
    return exposure.totalText + "  (tax " + exposure.taxText + " + interest " + exposure.interestText + ")";
  }

  // ---------- the section 2(6) condition editor ----------
  //
  // The question text, the citation and which answer keeps the supply an
  // export all come from the server, so there is one copy of them and it is
  // the one the arithmetic uses.

  // The date matters too: the intermediary rule ended on 30 March 2026. A blank
  // date is today, taken by the server at that moment.
  function renderConditions(host, answers, onChange, date) {
    var params = Object.keys(answers).map(function (k) {
      return encodeURIComponent(k) + "=" + encodeURIComponent(answers[k] || "");
    }).join("&") + "&date=" + encodeURIComponent(date || "");
    return get("/api/assess?" + params).then(function (result) {
      clear(host);
      var wrap = el("div", "conds");
      result.conditions.forEach(function (row) {
        wrap.appendChild(conditionRow(row, answers, onChange));
      });
      host.appendChild(wrap);
      return result;
    });
  }

  function conditionRow(row, answers, onChange) {
    var box = el("div", "cond " + row.state);
    box.appendChild(el("div", "q", row.question));
    box.appendChild(el("div", "cite", row.cite));
    box.appendChild(el("div", "why", row.note));

    var answersRow = el("div", "answers");
    [["yes", "Yes"], ["no", "No"], ["", "Not checked"]].forEach(function (choice) {
      var button = el("button", null, choice[1]);
      button.type = "button";
      button.setAttribute("aria-pressed", (answers[row.key] || "") === choice[0] ? "true" : "false");
      button.addEventListener("click", function () {
        answers[row.key] = choice[0];
        onChange();
      });
      answersRow.appendChild(button);
    });
    answersRow.appendChild(el("span", "wanted", row.wanted ? "an export needs: " + row.wanted : "either answer will do"));
    box.appendChild(answersRow);
    return box;
  }

  function verdictPanel(host, result) {
    clear(host);
    var tone = result.verdict === "export" ? "yes" : (result.verdict === "not-export" ? "no" : "unknown");
    var panel = el("div", "verdict " + tone);
    panel.appendChild(el("div", "k", "Section 2(6) of the IGST Act, 2017"));
    panel.appendChild(el("div", "v", result.verdict === "export" ? "An export of service, on these answers"
      : (result.verdict === "not-export" ? "Not an export of service" : "Not answered")));
    panel.appendChild(el("div", "sub", result.headline));
    var notes = el("ul");
    result.notes.forEach(function (note) { notes.appendChild(el("li", null, note)); });
    panel.appendChild(notes);
    host.appendChild(panel);
  }

  // ---------- invoices ----------

  function renderInvoiceTable() {
    var body = $("invoice-table").tBodies[0];
    clear(body);
    state.invoices.forEach(function (inv) {
      var tr = el("tr");
      td(tr, inv.number, "mono");
      td(tr, inv.date, "mono");
      td(tr, inv.client);
      td(tr, inv.currency + " " + inv.valueText, "num");
      td(tr, inv.inrValueText, "num");
      td(tr, inv.route === "igst" ? "on payment" : "under LUT", "mono");
      td(tr, inv.verdict, "mono");

      var acts = td(tr, "", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillInvoiceForm(inv); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeInvoice(inv.number); });
      acts.appendChild(remove);
      body.appendChild(tr);
    });
    labelCells($("invoice-table"));
    $("invoice-empty").hidden = state.invoices.length > 0;

    var clients = $("clients");
    clear(clients);
    state.clients.forEach(function (name) {
      var option = el("option");
      option.value = name;
      clients.appendChild(option);
    });
    var currencies = $("currencies");
    clear(currencies);
    var codes = state.currencies.slice();
    if (codes.indexOf(state.settings.defaultCurrency) < 0) codes.push(state.settings.defaultCurrency);
    codes.forEach(function (code) {
      var option = el("option");
      option.value = code;
      currencies.appendChild(option);
    });
  }

  function fillInvoiceForm(inv) {
    editing = inv.number;
    $("inv-number").value = inv.number;
    $("inv-date").value = inv.date;
    $("inv-client").value = inv.client;
    $("inv-country").value = inv.clientCountry;
    $("inv-description").value = inv.description;
    $("inv-currency").value = inv.currency;
    $("inv-value").value = inv.valueText;
    $("inv-inr").value = inv.inrValueText;
    $("inv-route").value = inv.route;
    $("inv-rate").value = inv.rateText === "0%" ? "" : inv.rateText.replace("%", "");
    $("inv-extended").value = inv.extendedTo;
    $("inv-femaext").value = inv.femaExtendedTo;
    $("inv-96a").value = inv.rule96AMonths ? String(inv.rule96AMonths) : "";
    $("inv-fema").value = inv.femaMonths ? String(inv.femaMonths) : "";
    $("inv-notes").value = inv.notes;
    invoiceConditions = copyConditions(inv.conditions);
    refreshInvoiceConditions();
    showTab("invoices");
    flash("Editing " + inv.number + ". Saving replaces it.", "");
  }

  function clearInvoiceForm() {
    editing = "";
    ["inv-number", "inv-date", "inv-client", "inv-country", "inv-description",
      "inv-value", "inv-inr", "inv-extended", "inv-femaext", "inv-96a", "inv-fema", "inv-notes"].forEach(function (id) {
        $(id).value = "";
      });
    $("inv-currency").value = state.settings.defaultCurrency;
    $("inv-route").value = "lut";
    $("inv-rate").value = state.settings.defaultIgstRate ? rateText(state.settings.defaultIgstRate) : "";
    invoiceConditions = copyConditions(state.settings.defaultConditions);
    refreshInvoiceConditions();
    flash("");
  }

  // rateText renders hundredths of a per cent without dividing: the server
  // sends the rate as an integer and the page must not turn it into a float.
  function rateText(rate) {
    var whole = Math.trunc(rate / 100);
    var frac = rate % 100;
    if (frac === 0) return String(whole);
    if (frac % 10 === 0) return whole + "." + (frac / 10);
    return whole + "." + (frac < 10 ? "0" + frac : String(frac));
  }

  function copyConditions(source) {
    var keys = ["supplierInIndia", "recipientOutsideIndia", "placeOfSupplyOutsideIndia",
      "notDistinctPerson", "intermediary", "performanceInIndia"];
    var out = {};
    keys.forEach(function (key) { out[key] = (source && source[key]) || ""; });
    return out;
  }

  function refreshInvoiceConditions() {
    renderConditions($("inv-conditions"), invoiceConditions, refreshInvoiceConditions, $("inv-date").value).catch(fail);
  }

  function saveInvoice() {
    var body = {
      number: $("inv-number").value,
      date: $("inv-date").value,
      client: $("inv-client").value,
      clientCountry: $("inv-country").value,
      description: $("inv-description").value,
      currency: $("inv-currency").value,
      value: $("inv-value").value,
      inrValue: $("inv-inr").value,
      route: $("inv-route").value,
      igstRate: $("inv-rate").value,
      conditions: invoiceConditions,
      rule96AMonths: Number($("inv-96a").value || 0),
      femaMonths: Number($("inv-fema").value || 0),
      extendedTo: $("inv-extended").value,
      femaExtendedTo: $("inv-femaext").value,
      notes: $("inv-notes").value
    };
    send("PUT", "/api/invoice", body).then(function (saved) {
      editing = "";
      return reload().then(function () {
        flash("Saved " + saved.number + ".", "ok");
      });
    }).catch(fail);
  }

  function removeInvoice(number) {
    send("DELETE", "/api/invoice?number=" + encodeURIComponent(number)).then(function (result) {
      if (detail === number) { detail = null; clear($("board-detail")); }
      return reload().then(function () {
        flash("Removed " + number + (result.mappingsFreed ? ", and the " + result.mappingsFreed + " mapping(s) to it." : "."), "ok");
      });
    }).catch(fail);
  }

  // ---------- receipts ----------

  function renderReceipts() {
    var host = $("receipt-list");
    clear(host);
    state.remittances.forEach(function (rem) {
      host.appendChild(receiptCard(rem));
    });
    $("receipt-empty").hidden = state.remittances.length > 0;
  }

  function receiptCard(rem) {
    var box = el("div", "receipt " + (rem.available > 0 ? "free" : "used"));
    var head = el("div", "head");
    head.appendChild(el("span", "ref", rem.ref));
    head.appendChild(el("span", "amt", rem.currency + " " + rem.amountText));
    if (rem.remitter) head.appendChild(el("span", "who2", "from " + rem.remitter));
    head.appendChild(el("span", "who2", "credited " + rem.date));
    box.appendChild(head);

    var dl = el("dl");
    var pairs = [
      ["Mapped", rem.currency + " " + rem.allocatedText],
      ["Still free", rem.currency + " " + rem.availableText]
    ];
    if (rem.chargesMinor) pairs.push(["Charges abroad", rem.currency + " " + rem.chargesText]);
    if (rem.inrCreditedPaise) pairs.push(["Rupees credited", "INR " + rem.inrCreditedText]);
    if (rem.purposeCode) pairs.push(["Purpose code", rem.purposeCode]);
    if (rem.brcNumber) pairs.push(["Certificate", rem.brcNumber + (rem.brcDate ? " · " + rem.brcDate : "")]);
    pairs.forEach(function (pair) {
      var cell = el("div");
      cell.appendChild(el("dt", null, pair[0]));
      cell.appendChild(el("dd", null, pair[1]));
      dl.appendChild(cell);
    });
    box.appendChild(dl);

    var mapped = state.allocations.filter(function (a) { return a.remittance === rem.ref; });
    if (mapped.length) {
      var maps = el("div", "maps");
      maps.appendChild(el("strong", null, "Put against"));
      var list = el("ul");
      mapped.forEach(function (a) {
        list.appendChild(el("li", null, a.currency + " " + a.amountText + " → " + a.invoice));
      });
      maps.appendChild(list);
      box.appendChild(maps);
    }

    var acts = el("div", "acts2");
    var suggest = el("button", null, "Suggest a spread");
    suggest.type = "button";
    suggest.addEventListener("click", function () { suggestFor(rem.ref, box); });
    acts.appendChild(suggest);

    var edit = el("button", null, "Edit");
    edit.type = "button";
    edit.addEventListener("click", function () { fillReceiptForm(rem); });
    acts.appendChild(edit);

    var remove = el("button", "danger", "Remove");
    remove.type = "button";
    remove.addEventListener("click", function () { removeReceipt(rem.ref); });
    acts.appendChild(remove);
    box.appendChild(acts);
    return box;
  }

  function suggestFor(ref, host) {
    get("/api/suggest" + query("&ref=" + encodeURIComponent(ref))).then(function (suggestion) {
      var existing = host.querySelector(".suggest");
      if (existing) host.removeChild(existing);
      var panel = el("div", "suggest");
      panel.appendChild(el("h4", null, "A proposal for " + suggestion.remittance));
      if (suggestion.lines.length) {
        var list = el("ul");
        suggestion.lines.forEach(function (line) {
          var item = el("li", null, line.propose.text + " → " + line.invoice + " (" + line.client + ", outstanding " + line.outstanding.text + ")");
          item.appendChild(el("span", "why3", line.reason + " · earliest deadline " + line.earliestDue));
          list.appendChild(item);
        });
        panel.appendChild(list);
        if (suggestion.unassigned.minor > 0) {
          panel.appendChild(el("p", "note2", "Left over: " + suggestion.unassigned.text));
        }
        var apply = el("button", null, "Save this mapping");
        apply.type = "button";
        apply.className = "btn primary";
        apply.addEventListener("click", function () {
          send("POST", "/api/suggest" + query("&ref=" + encodeURIComponent(ref)))
            .then(function () { return reload(); })
            .then(function () { flash("Mapped " + ref + ".", "ok"); })
            .catch(fail);
        });
        panel.appendChild(apply);
      }
      panel.appendChild(el("p", "note2", suggestion.note));
      host.appendChild(panel);
    }).catch(fail);
  }

  function fillReceiptForm(rem) {
    $("rem-ref").value = rem.ref;
    $("rem-date").value = rem.date;
    $("rem-remitter").value = rem.remitter;
    $("rem-currency").value = rem.currency;
    $("rem-amount").value = rem.amountText;
    $("rem-charges").value = rem.chargesMinor ? rem.chargesText : "";
    $("rem-inr").value = rem.inrCreditedPaise ? rem.inrCreditedText : "";
    $("rem-purpose").value = rem.purposeCode;
    $("rem-brc").value = rem.brcNumber;
    $("rem-brcdate").value = rem.brcDate;
    $("rem-notes").value = rem.notes;
    flash("Editing " + rem.ref + ". Saving replaces it.", "");
  }

  function clearReceiptForm() {
    ["rem-ref", "rem-date", "rem-remitter", "rem-amount", "rem-charges", "rem-inr",
      "rem-purpose", "rem-brc", "rem-brcdate", "rem-notes"].forEach(function (id) { $(id).value = ""; });
    $("rem-currency").value = state.settings.defaultCurrency;
    flash("");
  }

  function saveReceipt() {
    var body = {
      ref: $("rem-ref").value,
      date: $("rem-date").value,
      remitter: $("rem-remitter").value,
      currency: $("rem-currency").value,
      amount: $("rem-amount").value,
      charges: $("rem-charges").value,
      inrCredited: $("rem-inr").value,
      purposeCode: $("rem-purpose").value,
      brcNumber: $("rem-brc").value,
      brcDate: $("rem-brcdate").value,
      notes: $("rem-notes").value
    };
    send("PUT", "/api/remittance", body).then(function (saved) {
      return reload().then(function () { flash("Saved " + saved.ref + ".", "ok"); });
    }).catch(fail);
  }

  function removeReceipt(ref) {
    send("DELETE", "/api/remittance?ref=" + encodeURIComponent(ref)).then(function (result) {
      return reload().then(function () {
        flash("Removed " + ref + (result.mappingsFreed ? ", and the " + result.mappingsFreed + " mapping(s) from it." : "."), "ok");
      });
    }).catch(fail);
  }

  function renderPickers() {
    var refs = $("map-ref");
    var chosenRef = refs.value;
    clear(refs);
    state.remittances.forEach(function (rem) {
      var option = el("option", null, rem.ref + " · " + rem.currency + " " + rem.availableText + " free");
      option.value = rem.ref;
      refs.appendChild(option);
    });
    refs.value = chosenRef;

    var invoices = $("map-invoice");
    var chosenInvoice = invoices.value;
    clear(invoices);
    state.invoices.forEach(function (inv) {
      var option = el("option", null, inv.number + " · " + inv.currency + " " + inv.valueText + " · " + inv.client);
      option.value = inv.number;
      invoices.appendChild(option);
    });
    invoices.value = chosenInvoice;

    var periods = $("ws-period");
    var chosenPeriod = periods.value;
    clear(periods);
    state.periods.forEach(function (p) {
      var option = el("option", null, p.label);
      option.value = p.value;
      periods.appendChild(option);
    });
    if (!state.periods.length) {
      var none = el("option", null, "no invoices yet");
      none.value = "";
      periods.appendChild(none);
    }
    periods.value = chosenPeriod || (state.periods.length ? state.periods[0].value : "");
  }

  function mapByHand() {
    var body = {
      remittance: $("map-ref").value,
      invoice: $("map-invoice").value,
      amount: $("map-amount").value || "0",
      notes: ""
    };
    send("PUT", "/api/allocation", body).then(function () {
      $("map-amount").value = "";
      return reload().then(function () { flash("Mapping saved.", "ok"); });
    }).catch(fail);
  }

  // ---------- the Letter of Undertaking ----------

  function renderLUT() {
    if (!lut) return;
    var host = $("lut-verdict");
    clear(host);
    var status = lut.status;
    var tone = "yes";
    if (status.state === "missing" || status.state === "filed-later") tone = "no";
    if (status.state === "renewal-due" || status.state === "renewal-urgent") tone = "warn";

    var panel = el("div", "verdict " + tone);
    panel.appendChild(el("div", "k", "As at " + status.asOf + " · " + status.yearLabel));
    panel.appendChild(el("div", "v", status.stateLabel));
    panel.appendChild(el("div", "sub", status.headline));
    if (status.arn) {
      panel.appendChild(el("div", "sub", "ARN " + status.arn + ", furnished " + status.filedOn +
        ". The year ends " + status.yearEnds + ", " + status.daysToYearEnd + " days away."));
    }
    if (status.actions.length) {
      var list = el("ul");
      status.actions.forEach(function (action) { list.appendChild(el("li", null, action)); });
      panel.appendChild(list);
    }
    var cites = el("div", "cites");
    status.cites.forEach(function (cite) { cites.appendChild(el("div", null, cite)); });
    panel.appendChild(cites);
    host.appendChild(panel);

    var body = $("lut-table").tBodies[0];
    clear(body);
    lut.years.forEach(function (year) {
      var tr = el("tr");
      td(tr, year.yearLabel, "mono");
      td(tr, year.arn || "—", "mono");
      td(tr, year.filedOn || "—", "mono");
      td(tr, year.invoices, "num");
      td(tr, year.uncovered, "num");
      td(tr, year.inrText, "num");
      td(tr, year.checklistDone + "/" + year.checklistAll, "mono");
      var acts = td(tr, "", "acts");
      if (year.filedOn) {
        var remove = el("button", "danger", "Remove");
        remove.type = "button";
        remove.addEventListener("click", function () { removeLUT(year.yearLabel); });
        acts.appendChild(remove);
      }
      if (year.uncovered > 0) tr.className = "gone";
      body.appendChild(tr);
    });

    labelCells($("lut-table"));
    renderChecklist();

    if (!$("lut-fy").value) $("lut-fy").value = lut.yearLabel;
  }

  function renderChecklist() {
    var host = $("lut-checklist");
    clear(host);
    var sheet = el("div", "sheet");
    sheet.appendChild(el("h3", null, "Before furnishing the " + lut.yearLabel + " undertaking"));
    sheet.appendChild(el("p", "prog", lut.done + " of " + lut.total + " ready"));
    var list = el("ul", "ticks");
    lut.checklist.forEach(function (item) {
      var li = el("li", item.done ? "done" : "");
      var label = el("label");
      var box = document.createElement("input");
      box.type = "checkbox";
      box.checked = item.done;
      box.addEventListener("change", function () {
        send("PUT", "/api/checklist", {
          financialYear: lut.yearLabel, item: item.key, done: box.checked
        }).then(function () { return loadLUT(); }).catch(fail);
      });
      label.appendChild(box);
      var text = el("span", null, item.text);
      text.appendChild(el("span", "cite2", item.cite));
      label.appendChild(text);
      li.appendChild(label);
      list.appendChild(li);
    });
    sheet.appendChild(list);
    host.appendChild(sheet);
  }

  function saveLUT() {
    send("PUT", "/api/lut", {
      financialYear: $("lut-fy").value,
      arn: $("lut-arn").value,
      filedOn: $("lut-filed").value,
      notes: ""
    }).then(function (saved) {
      $("lut-arn").value = "";
      $("lut-filed").value = "";
      return reload().then(function () { flash("Recorded the undertaking for " + saved.financialYear + ".", "ok"); });
    }).catch(fail);
  }

  function removeLUT(label) {
    send("DELETE", "/api/lut?fy=" + encodeURIComponent(label)).then(function () {
      return reload().then(function () { flash("Removed the " + label + " undertaking.", "ok"); });
    }).catch(fail);
  }

  // ---------- the worksheet ----------

  function renderWorksheet(sheet) {
    var host = $("worksheet-body");
    clear(host);
    host.appendChild(el("h3", "sub", "FORM GSTR-1, Table 6A · " + sheet.periodLabel));

    var totals = el("div", "wstot");
    [
      ["Table 6A, taxable value", sheet.table6A.taxableInrText, sheet.table6A.invoices + " invoice(s)"],
      ["of which under LUT", sheet.table6AWithout.taxableInrText, sheet.table6AWithout.invoices + " invoice(s), no tax"],
      ["of which on payment of tax", sheet.table6AWith.taxableInrText, "tax " + sheet.table6AWith.igstText],
      ["GSTR-3B, Table 3.1(b)", sheet.table31B.taxableInrText, "tax " + sheet.table31B.igstText]
    ].forEach(function (t) {
      var box = el("div", "t");
      box.appendChild(el("div", "l", t[0]));
      box.appendChild(el("div", "n", t[1]));
      box.appendChild(el("div", "s", t[2]));
      totals.appendChild(box);
    });
    host.appendChild(totals);

    sheet.warnings.forEach(function (warning) {
      host.appendChild(el("div", "wswarn", warning));
    });

    host.appendChild(worksheetTable(sheet.rows, false));
    if (sheet.excluded.length) {
      host.appendChild(el("h3", "sub", "Left out of Table 6A by this tool"));
      host.appendChild(worksheetTable(sheet.excluded, true));
    }
    sheet.notes.forEach(function (note) { host.appendChild(el("p", "wsnote", note)); });

    $("dl-worksheet").href = "/api/worksheet.csv" + query("&period=" + encodeURIComponent(sheet.period.year + "-" +
      (sheet.period.month < 10 ? "0" + sheet.period.month : String(sheet.period.month))));
  }

  function worksheetTable(rows, excluded) {
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var table = el("table", "breakdown board");
    var head = el("thead");
    var headRow = el("tr");
    ["Invoice", "Date", "Client", "Invoice value", "Taxable value (INR)", "Route", "IGST (INR)", "Received", "Check"].forEach(function (name, i) {
      headRow.appendChild(el("th", i >= 3 && i <= 6 ? "num" : "", name));
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    rows.forEach(function (row) {
      var tr = el("tr", excluded ? "gone" : "");
      td(tr, row.invoice, "mono");
      td(tr, row.date, "mono");
      td(tr, row.client);
      td(tr, row.foreignValue.text, "num");
      td(tr, row.taxableInrText, "num");
      td(tr, row.routeCode, "mono");
      td(tr, row.igstText, "num");
      td(tr, row.realised.text, "num");
      td(tr, row.warnings.join(" "), "auth");
      body.appendChild(tr);
    });
    table.appendChild(body);
    labelCells(table);
    wrap.appendChild(table);
    if (!rows.length) wrap.appendChild(el("p", "empty", "Nothing in this period."));
    return wrap;
  }

  function renderYear(year) {
    var host = $("worksheet-body");
    clear(host);
    host.appendChild(el("h3", "sub", "Financial year " + year.yearLabel + ", month by month"));

    var totals = el("div", "wstot");
    [
      ["Table 6A for the year", year.table6A.taxableInrText, year.table6A.invoices + " invoice(s)"],
      ["Tax paid on exports", year.table6A.igstText, "on the invoices exported on payment of tax"],
      ["Left out of Table 6A", String(year.excluded), "invoices that fail a condition of section 2(6)"]
    ].forEach(function (t) {
      var box = el("div", "t");
      box.appendChild(el("div", "l", t[0]));
      box.appendChild(el("div", "n", t[1]));
      box.appendChild(el("div", "s", t[2]));
      totals.appendChild(box);
    });
    host.appendChild(totals);

    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var table = el("table", "breakdown");
    var head = el("thead");
    var headRow = el("tr");
    ["Period", "Invoices", "Table 6A taxable value", "IGST", "Left out", "Warnings"].forEach(function (name, i) {
      headRow.appendChild(el("th", i >= 1 ? "num" : "", name));
    });
    head.appendChild(headRow);
    table.appendChild(head);
    var body = el("tbody");
    year.periods.forEach(function (period) {
      var tr = el("tr");
      td(tr, period.periodLabel);
      td(tr, period.table6A.invoices, "num");
      td(tr, period.table6A.taxableInrText, "num");
      td(tr, period.table6A.igstText, "num");
      td(tr, period.excluded, "num");
      td(tr, period.warnings, "num");
      body.appendChild(tr);
    });
    table.appendChild(body);
    labelCells(table);
    wrap.appendChild(table);
    host.appendChild(wrap);
    if (!year.periods.length) host.appendChild(el("p", "empty", "No invoices in that financial year."));
    year.notes.forEach(function (note) { host.appendChild(el("p", "wsnote", note)); });
  }

  // ---------- the standalone test ----------

  function refreshTest() {
    renderConditions($("test-conditions"), testConditions, refreshTest, $("test-date").value).then(function (result) {
      verdictPanel($("test-verdict"), result);
    }).catch(fail);
  }

  // ---------- registration and settings ----------

  function renderRegistration() {
    $("biz-name").value = state.business.legalName;
    $("biz-gstin").value = state.business.gstin;
    $("biz-bank").value = state.business.adBank;
    $("biz-notes").value = state.business.notes;
  }

  function renderSettings() {
    var s = state.settings;
    renderStaleFEMA($("settings-stale"));
    $("set-96a").value = String(s.rule96AMonths);
    $("set-grace").value = String(s.rule96AGraceDays);
    $("set-fema").value = s.femaMonths ? String(s.femaMonths) : "";
    $("set-interest").value = rateText(s.interestRate);
    $("set-days").value = String(s.daysInYear);
    $("set-rate").value = rateText(s.defaultIgstRate);
    $("set-watch").value = String(s.watchDays);
    $("set-urgent").value = String(s.urgentDays);
    $("set-lutremind").value = String(s.lutReminderDays);
    $("set-luturgent").value = String(s.lutUrgentDays);
    $("set-currency").value = s.defaultCurrency;
  }

  function settingsBody() {
    return {
      business: {
        legalName: $("biz-name").value,
        gstin: $("biz-gstin").value,
        adBank: $("biz-bank").value,
        notes: $("biz-notes").value
      },
      settings: {
        rule96AMonths: Number($("set-96a").value || 0),
        rule96AGraceDays: Number($("set-grace").value || 0),
        femaMonths: Number($("set-fema").value || 0),
        interestRate: $("set-interest").value,
        daysInYear: Number($("set-days").value || 0),
        watchDays: Number($("set-watch").value || 0),
        urgentDays: Number($("set-urgent").value || 0),
        lutReminderDays: Number($("set-lutremind").value || 0),
        lutUrgentDays: Number($("set-luturgent").value || 0),
        defaultCurrency: $("set-currency").value,
        defaultIgstRate: $("set-rate").value,
        defaultConditions: state.settings.defaultConditions
      }
    };
  }

  function saveSettings() {
    send("PUT", "/api/settings", settingsBody()).then(function () {
      return reload().then(function () { flash("Settings saved.", "ok"); });
    }).catch(fail);
  }

  function resetSettings() {
    var d = state.defaults;
    $("set-96a").value = String(d.rule96AMonths);
    $("set-grace").value = String(d.rule96AGraceDays);
    $("set-fema").value = d.femaMonths ? String(d.femaMonths) : "";
    $("set-interest").value = rateText(d.interestRate);
    $("set-days").value = String(d.daysInYear);
    $("set-rate").value = rateText(d.defaultIgstRate);
    $("set-watch").value = String(d.watchDays);
    $("set-urgent").value = String(d.urgentDays);
    $("set-lutremind").value = String(d.lutReminderDays);
    $("set-luturgent").value = String(d.lutUrgentDays);
    $("set-currency").value = d.defaultCurrency;
    flash("These are the shipped defaults. They are starting points, not current rules — save them if you want them.", "");
  }

  // ---------- import ----------

  function importFile(file) {
    var kind = $("import-kind").value;
    var mode = $("import-mode").value;
    file.text().then(function (text) {
      return sendText("/api/" + kind + ".csv?mode=" + encodeURIComponent(mode), text);
    }).then(function (result) {
      var host = $("import-report");
      clear(host);
      host.appendChild(el("p", null, "Read " + result.read + ", saved " + result.saved + ", mode " + result.mode + "."));
      if (result.warnings.length) {
        var list = el("ul", "warn-list");
        result.warnings.forEach(function (warning) { list.appendChild(el("li", null, warning)); });
        host.appendChild(list);
      }
      return reload();
    }).catch(function (err) {
      clear($("import-report"));
      fail(err);
    });
  }

  // ---------- tabs and wiring ----------

  var tabs = ["board", "invoices", "receipts", "lut", "worksheet", "test", "data"];

  function showTab(name) {
    tabs.forEach(function (tab) {
      $("panel-" + tab).hidden = tab !== name;
    });
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-tab") === name ? "true" : "false");
    });
  }

  function start() {
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
    });

    $("asof").addEventListener("change", function () {
      loadBoard().then(loadLUT).then(loadWorksheet).catch(fail);
    });
    $("fy-pick").addEventListener("change", function () {
      loadLUT().then(loadWorksheet).catch(fail);
    });

    $("inv-save").addEventListener("click", saveInvoice);
    $("inv-clear").addEventListener("click", clearInvoiceForm);
    $("inv-date").addEventListener("change", refreshInvoiceConditions);
    $("test-date").addEventListener("change", refreshTest);
    $("rem-save").addEventListener("click", saveReceipt);
    $("rem-clear").addEventListener("click", clearReceiptForm);
    $("map-save").addEventListener("click", mapByHand);
    $("lut-save").addEventListener("click", saveLUT);
    $("set-save").addEventListener("click", saveSettings);
    $("set-reset").addEventListener("click", resetSettings);
    $("ws-period").addEventListener("change", function () { loadWorksheet().catch(fail); });
    $("ws-view").addEventListener("change", function () { loadWorksheet().catch(fail); });
    $("import-file").addEventListener("change", function (event) {
      if (event.target.files && event.target.files[0]) importFile(event.target.files[0]);
    });

    testConditions = copyConditions(null);

    reload().then(function () {
      if (!$("inv-currency").value) clearInvoiceForm();
      if (!$("rem-currency").value) $("rem-currency").value = state.settings.defaultCurrency;
      testConditions = copyConditions(state.settings.defaultConditions);
      refreshTest();
    }).catch(fail);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
