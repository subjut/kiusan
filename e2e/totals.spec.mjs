// The collapsible totals in a real browser: the block starts collapsed
// (the rows out of the flow), the "Total" caption flips it, the caption
// word stays where it is, and the submit bar below the table moves with
// the state. The viewer's open/closed choice also sticks per poll — a
// localStorage pin keyed on the poll's user link, so a reload remembers
// it and a different poll starts fresh. A fresh one-slot poll is created
// for it — the seeded tables are all size-capped and their scroll ports
// are already at maximum height, so the bar's movement can't be observed
// on them.
import { test, expect } from "@playwright/test";

// Create a one-slot meeting poll and return its admin URL path.
async function createPoll(request, title) {
	const end = new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10);
	const res = await request.post("/meet-form", {
		form: {
			title,
			timezone: "Europe/Berlin",
			enddate: end,
			slot0: new Date().toISOString().slice(0, 10) + "T10:00",
		},
	});
	expect(res.status()).toBe(200);
	return new URL(res.url()).pathname;
}

test("the totals block flips open and closed, moving the submit bar", async ({ page, request }) => {
	const adminUrl = await createPoll(request, "E2E totals poll");
	await page.goto(adminUrl);
	// let the swap-loaded Inter settle so the reflow can't move the
	// caption between the collapsed and expanded measurements
	await page.evaluate(() => document.fonts.ready);

	const toggle = page.locator("tr.totals-gap .totals-toggle");
	const gap = page.locator("tr.totals-gap");
	const rows = page.locator("tr.totals-row");
	const bar = page.locator("#answer-form .form-actions");

	// Collapsed by default: the rows are out of the flow.
	await expect(toggle).toHaveAttribute("aria-expanded", "false");
	await expect(rows.first()).toBeHidden();
	// The assertions measure absolute positions: keep the viewport
	// pinned (toBeVisible below auto-scrolls the revealed rows).
	const toTop = () => page.evaluate(() => window.scrollTo(0, 0));
	await toTop();
	const yCap0 = (await gap.boundingBox()).y;
	const yBar0 = (await bar.boundingBox()).y;

	// Open: the rows appear below the caption — the bar moves down, the
	// caption stays where it is.
	await toggle.click();
	await expect(toggle).toHaveAttribute("aria-expanded", "true");
	await expect(rows.first()).toBeVisible();
	await toTop();
	const yBar1 = (await bar.boundingBox()).y;
	expect(yBar1).toBeGreaterThan(yBar0);
	expect(Math.abs((await gap.boundingBox()).y - yCap0)).toBeLessThanOrEqual(1);

	// Closed again: everything returns.
	await toggle.click();
	await expect(toggle).toHaveAttribute("aria-expanded", "false");
	await expect(rows.first()).toBeHidden();
	await toTop();
	expect(Math.abs((await bar.boundingBox()).y - yBar0)).toBeLessThanOrEqual(1);
});

test("the totals state sticks per poll across a reload, isolated per poll", async ({ page, request }) => {
	const urlA = await createPoll(request, "E2E totals pin A");
	const urlB = await createPoll(request, "E2E totals pin B");

	await page.goto(urlA);
	const toggle = page.locator("tr.totals-gap .totals-toggle");
	const rows = page.locator("tr.totals-row");

	// Open the totals on poll A; a fresh load is collapsed, then it
	// stays open through a reload (the pin is keyed on the poll).
	await expect(toggle).toHaveAttribute("aria-expanded", "false");
	await toggle.click();
	await expect(toggle).toHaveAttribute("aria-expanded", "true");
	await expect(rows.first()).toBeVisible();
	await page.reload();
	await expect(toggle).toHaveAttribute("aria-expanded", "true");
	await expect(rows.first()).toBeVisible();

	// A different poll keeps its own (collapsed) state.
	await page.goto(urlB);
	const toggleB = page.locator("tr.totals-gap .totals-toggle");
	await expect(toggleB).toHaveAttribute("aria-expanded", "false");
	await expect(page.locator("tr.totals-row").first()).toBeHidden();
});
