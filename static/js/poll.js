// poll.js — unified answers table behaviour for the poll page (vanilla, no deps).
//
// The table holds a row per respondent and exactly one form row — the empty
// last row while the viewer has no answer, or a row opened for editing via
// ?edit=. Each form cell carries green / yellow / red toggle buttons
// (yellow only when the poll is not single-slot) and a hidden input
// holding the state ("g", "y", "r", or "" = unmarked/neutral). Each
// button toggles its own mark — red "no" is a stored answer, just like
// green / maybe — so a cell is tinted red only while it is explicitly
// marked no, and stays neutral until the viewer picks something.
// Single-slot polls grey out the other cells once a slot is marked green
// (a signup; a "no" does not count); the server re-checks on submit.
// Trash icons fill and submit the page's hidden delete form.

(function () {
	"use strict";

	function paintCell(cell) {
		var v = cell.getAttribute("data-status") || "";
		cell.classList.remove("st-g", "st-y", "st-r");
		if (v === "g") cell.classList.add("st-g");
		else if (v === "y") cell.classList.add("st-y");
		else if (v === "r") cell.classList.add("st-r");
		// Unmarked (v === "") stays neutral — no tint, no pressed button.
		var g = cell.querySelector(".mark-g");
		if (g) g.setAttribute("aria-pressed", v === "g" ? "true" : "false");
		var y = cell.querySelector(".mark-y");
		if (y) y.setAttribute("aria-pressed", v === "y" ? "true" : "false");
		var r = cell.querySelector(".mark-r");
		if (r) r.setAttribute("aria-pressed", v === "r" ? "true" : "false");
	}

	// Wire one answers form: its form cells and their hidden inputs.
	function wire(form, single) {
		var cells = Array.prototype.slice.call(form.querySelectorAll("td.form-cell"));

		function greyOut() {
			var marked = null;
			cells.forEach(function (c) {
				// Only a green signup locks the single-slot poll — a red
				// "no" is a rejection, not a slot choice, so it doesn't
				// grey out the rest.
				if (c.getAttribute("data-status") === "g") marked = c;
			});
			cells.forEach(function (c) {
				var off = single && marked !== null && c !== marked;
				c.classList.toggle("greyed", off);
				c.querySelectorAll("button.mark").forEach(function (b) {
					b.disabled = off;
				});
			});
		}

		function setStatus(cell, v) {
			cell.setAttribute("data-status", v);
			var input = cell.querySelector('input[type="hidden"]');
			if (input) input.value = v;
			paintCell(cell);
			greyOut();
		}

		form.addEventListener("click", function (e) {
			var btn = e.target.closest("button.mark");
			if (!btn || btn.disabled) return;
			var cell = btn.closest("td.form-cell");
			if (!cell) return;
			var current = cell.getAttribute("data-status") || "";
			if (btn.classList.contains("mark-g")) {
				setStatus(cell, current === "g" ? "" : "g");
			} else if (btn.classList.contains("mark-y")) {
				setStatus(cell, current === "y" ? "" : "y");
			} else if (btn.classList.contains("mark-r")) {
				setStatus(cell, current === "r" ? "" : "r");
			}
		});

		cells.forEach(function (c) {
			setStatus(c, c.getAttribute("data-status") || "");
		});
	}

	var main = document.getElementById("answer-form");
	if (main) {
		wire(main, main.getAttribute("data-single") === "true");
	}

})();
