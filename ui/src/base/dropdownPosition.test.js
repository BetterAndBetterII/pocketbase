import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { computeDropdownPosition, findDropdownInvoker, supportsAnchorPositioning } from "./dropdownPosition.js";

test("dropdown.css resets popover inset when CSS anchor positioning is missing", () => {
    const css = readFileSync(new URL("../css/dropdown.css", import.meta.url), "utf8");

    // UA stylesheet: [popover] { position: fixed; inset: 0; margin: auto }.
    // .dropdown { margin: 5px 0 } overrides margin:auto. Without position-area
    // (Firefox ESR 140) that pins the menu at the viewport origin.
    assert.match(css, /@supports not \(position-area:\s*bottom\)/);
    const fallback = css.split(/@supports not \(position-area:\s*bottom\)/)[1];
    assert.ok(fallback.includes("inset: auto") || fallback.includes("inset:auto"));
});

test("places the dropdown below the invoker instead of the viewport origin", () => {
    const pos = computeDropdownPosition(
        { top: 200, left: 400, bottom: 240, right: 520, width: 120, height: 40 },
        { width: 120, height: 80 },
        { width: 1024, height: 768 },
    );

    assert.notEqual(pos.top, 0);
    assert.notEqual(pos.left, 0);
    assert.equal(pos.top, 245); // below invoker + 5px gap
    assert.equal(pos.left, 400); // same left edge when widths match
});

test("aligns to the invoker end edge when the menu is wider (position-area: bottom span-left)", () => {
    const pos = computeDropdownPosition(
        { top: 100, left: 800, bottom: 130, right: 880, width: 80, height: 30 },
        { width: 160, height: 90 },
        { width: 1024, height: 768 },
        { align: "end" },
    );

    assert.equal(pos.left, 720); // 880 - 160
    assert.equal(pos.top, 135);
});

test("aligns to the invoker start edge for .left menus (position-area: bottom span-right)", () => {
    const pos = computeDropdownPosition(
        { top: 100, left: 20, bottom: 130, right: 100, width: 80, height: 30 },
        { width: 160, height: 90 },
        { width: 1024, height: 768 },
        { align: "start" },
    );

    assert.equal(pos.left, 20);
    assert.equal(pos.top, 135);
});

test("flips above the invoker when there is not enough space below", () => {
    const pos = computeDropdownPosition(
        { top: 700, left: 100, bottom: 740, right: 220, width: 120, height: 40 },
        { width: 120, height: 80 },
        { width: 1024, height: 768 },
    );

    assert.equal(pos.top, 615); // 700 - 5 - 80
    assert.equal(pos.left, 100);
});

test("supportsAnchorPositioning is false without CSS.supports", () => {
    assert.equal(supportsAnchorPositioning(), false);
});

test("findDropdownInvoker prefers the toggle event source", () => {
    const source = { id: "btn" };
    const dropdown = { contains: () => false };
    assert.equal(findDropdownInvoker(dropdown, { source }), source);
});

test("findDropdownInvoker ignores a source inside the dropdown", () => {
    const source = { id: "item" };
    const dropdown = {
        contains: (el) => el === source,
        parentElement: null,
    };
    assert.equal(findDropdownInvoker(dropdown, { source }), null);
});

test("clamps the dropdown inside the viewport", () => {
    const pos = computeDropdownPosition(
        { top: 10, left: 980, bottom: 40, right: 1020, width: 40, height: 30 },
        { width: 150, height: 200 },
        { width: 1024, height: 200 },
        { align: "start" },
    );

    assert.equal(pos.left, 874); // 1024 - 150
    assert.equal(pos.top, 0);
});
