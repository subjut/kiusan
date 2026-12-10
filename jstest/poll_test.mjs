// poll.js — the meeting page's answers form row: the green / yellow / red
// mark toggles (red "no" is an explicit stored mark), the hidden state
// inputs, and the single-slot grey-out.
import test from "node:test";
import assert from "node:assert/strict";
import { boot, settled, click } from "./harness.mjs";

const S1 = "2026-11-01T10:00Z";
const S2 = "2026-11-02T10:00Z";
const S3 = "2026-11-03T10:00Z";

function formCell(slot, { status = "", yellow = true } = {}) {
	return `<td class="cell form-cell" data-slot="${slot}" data-status="${status}">
	<input type="hidden" name="a${slot}" value="${status}">
	<div class="mark-stack">
	  <button type="button" class="mark mark-g" aria-pressed="false">✓</button>
	  ${yellow ? '<button type="button" class="mark mark-y" aria-pressed="false">(✓)</button>' : ""}
	  <button type="button" class="mark mark-r" aria-pressed="${status === "r" ? "true" : "false"}">✗</button>
	</div>
  </td>`;
}

// The table's submitted-answers row stays untouched by the wiring — the
// fixture carries one so the tests can assert that.
function fixture({ single = false, prefill = [] } = {}) {
	const cells = [S1, S2, S3].map((s, i) =>
		formCell(s, { status: prefill[i] || "", yellow: !single }));
	return `<form id="answer-form" data-single="${single}">
	<div class="table-breakout"><div class="table-scroll"><table class="answers-table">
	<thead>
	<tr><th rowspan="2">Name</th><th>11/01</th><th>11/02</th><th>11/03</th></tr>
	<tr><th>10:00</th><th>10:00</th><th>10:00</th></tr>
	</thead>
	<tbody>
	<tr><td>alice</td><td class="cell st-g">✓</td><td class="cell">✗</td><td class="cell st-y">(✓)</td></tr>
	<tr class="form-row">
	  <td><input type="text" id="name" name="name" maxlength="50" required></td>
	  ${cells.join("\n")}
	</tr>
	</tbody>
	</table></div></div>
  </form>`;
}

async function page(opts = {}) {
	const w = boot(fixture(opts), { scripts: ["page.js", "poll.js"] });
	await settled(w);
	return w;
}

const cells = (w) => [...w.document.querySelectorAll("td.form-cell")];

test("a green mark toggles on and off", async (t) => {
	const w = await page();
	const c = cells(w)[0];
	click(w, c.querySelector(".mark-g"));
	assert.equal(c.getAttribute("data-status"), "g");
	assert.ok(c.classList.contains("st-g"));
	assert.equal(c.querySelector("input").value, "g");
	assert.equal(c.querySelector(".mark-g").getAttribute("aria-pressed"), "true");
	click(w, c.querySelector(".mark-g"));
	assert.equal(c.getAttribute("data-status"), "");
	assert.equal(c.querySelector("input").value, "");
	assert.equal(c.querySelector(".mark-g").getAttribute("aria-pressed"), "false");
	// clearing returns the cell to neutral — no tint, no pressed button
	assert.ok(!c.classList.contains("st-g"));
	assert.ok(!c.classList.contains("st-r"));
	assert.equal(c.querySelector(".mark-r").getAttribute("aria-pressed"), "false");
});

// The red "no" mark toggles like the others: an unmarked cell starts
// neutral, a press stores "r" (red tint, pressed ✗), a second press
// clears it back to neutral. In a single-slot poll a "no" does not grey
// out the other cells — only a green signup does.
test("the red no mark toggles and never marks a single-slot poll", async (t) => {
	let w = await page();
	let c = cells(w)[0];
	assert.ok(!c.classList.contains("st-r"));
	assert.equal(c.querySelector(".mark-r").getAttribute("aria-pressed"), "false");
	click(w, c.querySelector(".mark-r"));
	assert.equal(c.getAttribute("data-status"), "r");
	assert.equal(c.querySelector("input").value, "r");
	assert.ok(c.classList.contains("st-r"));
	assert.equal(c.querySelector(".mark-r").getAttribute("aria-pressed"), "true");
	click(w, c.querySelector(".mark-r"));
	assert.equal(c.getAttribute("data-status"), "");
	assert.equal(c.querySelector("input").value, "");
	assert.ok(!c.classList.contains("st-r"));
	assert.equal(c.querySelector(".mark-r").getAttribute("aria-pressed"), "false");

	w = await page({ single: true });
	c = cells(w)[1];
	click(w, c.querySelector(".mark-r"));
	assert.equal(c.getAttribute("data-status"), "r");
	assert.ok(!cells(w)[0].classList.contains("greyed"));
	assert.ok(!cells(w)[2].classList.contains("greyed"));
	// a green signup (over the "no") greys out the other cells
	click(w, c.querySelector(".mark-g"));
	assert.equal(c.getAttribute("data-status"), "g");
	assert.ok(cells(w)[0].classList.contains("greyed"));
	assert.ok(cells(w)[2].classList.contains("greyed"));
});

test("yellow toggles, and a mark switches between the two", async (t) => {
	const w = await page();
	const c = cells(w)[1];
	click(w, c.querySelector(".mark-y"));
	assert.equal(c.getAttribute("data-status"), "y");
	assert.ok(c.classList.contains("st-y"));
	assert.equal(c.querySelector(".mark-y").getAttribute("aria-pressed"), "true");
	// green replaces yellow (one state per cell)
	click(w, c.querySelector(".mark-g"));
	assert.equal(c.getAttribute("data-status"), "g");
	assert.ok(c.classList.contains("st-g"));
	assert.ok(!c.classList.contains("st-y"));
	assert.equal(c.querySelector(".mark-y").getAttribute("aria-pressed"), "false");
});

test("submitted answer rows are left alone", async (t) => {
	const w = await page();
	const alice = w.document.querySelector("tbody tr");
	const tds = [...alice.querySelectorAll("td")];
	click(w, cells(w)[0].querySelector(".mark-g"));
	assert.deepEqual(tds.slice(1).map((td) => td.className),
		["cell st-g", "cell", "cell st-y"]);
});

test("a multi-slot poll keeps every cell clickable", async (t) => {
	const w = await page();
	const all = cells(w);
	click(w, all[1].querySelector(".mark-g"));
	assert.ok(!all[0].classList.contains("greyed"));
	assert.ok(!all[2].classList.contains("greyed"));
	for (const c of all)
		for (const b of c.querySelectorAll("button.mark"))
			assert.ok(!b.disabled);
});

test("a single-slot poll greys out the other slots", async (t) => {
	const w = await page({ single: true });
	const all = cells(w);
	click(w, all[1].querySelector(".mark-g"));
	assert.equal(all[1].getAttribute("data-status"), "g");
	assert.ok(!all[1].classList.contains("greyed"));
	for (const c of [all[0], all[2]]) {
		assert.ok(c.classList.contains("greyed"));
		for (const b of c.querySelectorAll("button.mark"))
			assert.ok(b.disabled);
	}
	// unmarking re-enables the rest
	click(w, all[1].querySelector(".mark-g"));
	assert.equal(all[1].getAttribute("data-status"), "");
	for (const c of all) {
		assert.ok(!c.classList.contains("greyed"));
		for (const b of c.querySelectorAll("button.mark"))
			assert.ok(!b.disabled);
	}
});

test("a greyed slot cannot be marked", async (t) => {
	const w = await page({ single: true });
	const all = cells(w);
	click(w, all[0].querySelector(".mark-g"));
	// the browser would not deliver a click to a disabled button at all;
	// the handler's own guard must drop it either way
	click(w, all[1].querySelector(".mark-g"));
	assert.equal(all[1].getAttribute("data-status"), "");
	assert.equal(all[0].getAttribute("data-status"), "g");
});

test("the sticky header is activated with measured row offsets", async (t) => {
	const w = await page();
	const table = w.document.querySelector(".answers-table");
	assert.ok(table.classList.contains("table-sticky"));
	// jsdom reports zero row heights — the offsets come out 0px (row 1
	// pins at the top) for as many header rows as the fixture has, and
	// the CSS's third-row fallback is left unset
	assert.equal(table.style.getPropertyValue("--th-1"), "0px");
	assert.equal(table.style.getPropertyValue("--th-2"), "0px");
	assert.equal(table.style.getPropertyValue("--th-3"), "");
});

test("an edited row is prefilled and editable", async (t) => {
	const w = await page({ prefill: ["g"] });
	const c = cells(w)[0];
	assert.equal(c.getAttribute("data-status"), "g");
	assert.ok(c.classList.contains("st-g"));
	assert.equal(c.querySelector("input").value, "g");
	assert.equal(c.querySelector(".mark-g").getAttribute("aria-pressed"), "true");
	click(w, c.querySelector(".mark-y"));
	assert.equal(c.getAttribute("data-status"), "y");
	assert.equal(c.querySelector("input").value, "y");
});

// ---- the totals toggle (page.js, shared with the vote page) ----

// Mirrors the template's collapsed default: the table's totals-collapsed
// class, the gap row's "Total" + chevron caption, the totals rows in the
// DOM (out of the flow while collapsed), the borderless
// final-footer-row, and the pre-footer class on the form row (the
// frame's bottom edge while the block is closed).
function totalsFixture() {
	return `<form id="answer-form" data-single="false">
	<div class="table-breakout"><div class="table-scroll"><table class="answers-table totals-collapsed" data-totals-key="pollkey123">
	<thead>
	<tr><th rowspan="2">Name</th><th>11/01</th><th>11/02</th></tr>
	<tr><th>10:00</th><th>10:00</th></tr>
	</thead>
	<tbody>
	<tr><td>alice</td><td class="cell st-g">Y</td><td class="cell">N</td></tr>
	<tr class="form-row pre-footer">
	  <td><input type="text" id="name" name="name" maxlength="50" required></td>
	  <td class="cell form-cell" data-slot="${S1}" data-status="">
	    <input type="hidden" name="a${S1}" value="">
	    <div class="mark-stack"><button type="button" class="mark mark-g" aria-pressed="false">Y</button></div>
	  </td>
	  <td class="cell form-cell" data-slot="${S2}" data-status="">
	    <input type="hidden" name="a${S2}" value="">
	    <div class="mark-stack"><button type="button" class="mark mark-g" aria-pressed="false">Y</button></div>
	  </td>
	</tr>
	<tr class="totals-gap">
	  <td><button type="button" class="totals-toggle" aria-expanded="false"><span>Total</span><span class="totals-caret" aria-hidden="true"></span></button></td>
	  <td></td><td></td>
	</tr>
	<tr class="totals-row tot-g"><td>Total <span class="totals-sym">Y</span></td><td class="totals-cell">1</td><td class="totals-cell">0</td></tr>
	<tr class="totals-row tot-g"><td>Total <span class="totals-sym">Y (Y)</span></td><td class="totals-cell">1</td><td class="totals-cell">1</td></tr>
	<tr class="final-footer-row"><td class="final-footer-name"></td><td class="final-footer-cell"></td><td class="final-footer-cell"></td></tr>
	</tbody>
	</table></div></div>
  </form>`;
}

test("the totals block starts collapsed with the caption toggle", async (t) => {
	const w = boot(totalsFixture(), { scripts: ["page.js", "poll.js"] });
	await settled(w);
	const table = w.document.querySelector(".answers-table");
	assert.ok(table.classList.contains("totals-collapsed"));
	const toggle = w.document.querySelector(".totals-toggle");
	assert.equal(toggle.getAttribute("aria-expanded"), "false");
	// the frame's bottom edge sits on the row above the gap (the form
	// row), not on any totals row
	assert.ok(w.document.querySelector("tr.form-row").classList.contains("pre-footer"));
	const rows = [...w.document.querySelectorAll("tr.totals-row")];
	assert.ok(rows.length === 2 && rows.every((r) => !r.classList.contains("pre-footer")));
});

test("the toggle flips the block open and closed, moving the frame edge", async (t) => {
	const w = boot(totalsFixture(), { scripts: ["page.js", "poll.js"] });
	await settled(w);
	const table = w.document.querySelector(".answers-table");
	const toggle = w.document.querySelector(".totals-toggle");
	const formRow = w.document.querySelector("tr.form-row");
	const lastTotals = w.document.querySelectorAll("tr.totals-row")[1];

	click(w, toggle);
	assert.ok(!table.classList.contains("totals-collapsed"));
	assert.equal(toggle.getAttribute("aria-expanded"), "true");
	// the frame's bottom edge moves to the last totals row
	assert.ok(!formRow.classList.contains("pre-footer"));
	assert.ok(lastTotals.classList.contains("pre-footer"));

	click(w, toggle);
	assert.ok(table.classList.contains("totals-collapsed"));
	assert.equal(toggle.getAttribute("aria-expanded"), "false");
	assert.ok(formRow.classList.contains("pre-footer"));
	assert.ok(!lastTotals.classList.contains("pre-footer"));
});

// The pin is a display preference per poll (the localStorage entry
// keyed on the table's data-totals-key): opening writes it, closing
// removes it, and a stored "1" expands the block right on load — a
// pin for another poll's key never touches this table.
test("the totals toggle's state pins per poll and hydrates on load", async (t) => {
	let w = boot(totalsFixture(), {
		head: '<script>localStorage.setItem("kiusan-totals-otherpoll", "1");</script>',
		scripts: ["page.js", "poll.js"],
	});
	await settled(w);
	assert.ok(w.document.querySelector(".answers-table").classList.contains("totals-collapsed"));

	w = boot(totalsFixture(), { scripts: ["page.js", "poll.js"] });
	await settled(w);
	const toggle = w.document.querySelector(".totals-toggle");
	assert.equal(w.localStorage.getItem("kiusan-totals-pollkey123"), null);
	click(w, toggle);
	assert.equal(w.localStorage.getItem("kiusan-totals-pollkey123"), "1");
	click(w, toggle);
	assert.equal(w.localStorage.getItem("kiusan-totals-pollkey123"), null);

	w = boot(totalsFixture(), {
		head: '<script>localStorage.setItem("kiusan-totals-pollkey123", "1");</script>',
		scripts: ["page.js", "poll.js"],
	});
	await settled(w);
	assert.ok(!w.document.querySelector(".answers-table").classList.contains("totals-collapsed"));
	assert.equal(w.document.querySelector(".totals-toggle").getAttribute("aria-expanded"), "true");
	// the frame's bottom edge hydrates with the state: on the last
	// totals row, off the form row
	assert.ok(!w.document.querySelector("tr.form-row").classList.contains("pre-footer"));
	assert.ok(w.document.querySelectorAll("tr.totals-row")[1].classList.contains("pre-footer"));
});
