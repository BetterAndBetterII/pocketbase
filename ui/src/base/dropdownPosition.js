/**
 * Positions .dropdown[popover] menus when CSS Anchor Positioning is unavailable
 * (e.g. Firefox ESR). Chromium/Safari keep using position-area.
 *
 * @param {object} anchor
 * @param {object} size
 * @param {object} viewport
 * @param {object} [options]
 * @return {{top: number, left: number}}
 */
export function computeDropdownPosition(anchor, size, viewport, options = {}) {
    const gap = options.gap ?? 5;
    const align = options.align ?? "end";

    let top = anchor.bottom + gap;
    const spaceBelow = viewport.height - top;
    const spaceAbove = anchor.top - gap;

    if (size.height > spaceBelow && spaceAbove > spaceBelow) {
        top = anchor.top - gap - size.height;
    }

    if (top + size.height > viewport.height) {
        top = viewport.height - size.height;
    }
    top = Math.max(0, top);

    let left = align == "start" ? anchor.left : anchor.right - size.width;
    if (left + size.width > viewport.width) {
        left = viewport.width - size.width;
    }
    left = Math.max(0, left);

    return { top, left };
}

export function supportsAnchorPositioning() {
    return typeof CSS !== "undefined"
        && typeof CSS.supports === "function"
        && CSS.supports("position-area", "bottom");
}

export function findDropdownInvoker(dropdown, toggleEvent) {
    const source = toggleEvent?.source;
    if (source && source !== dropdown && !dropdown.contains(source)) {
        return source;
    }

    if (dropdown.id) {
        const escaped = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(dropdown.id) : dropdown.id;
        const byAttr = document.querySelector("[popovertarget='" + escaped + "']");
        if (byAttr) {
            return byAttr;
        }
    }

    const parent = dropdown.parentElement;
    if (!parent) {
        return null;
    }

    if (parent.popoverTargetElement === dropdown) {
        return parent;
    }

    for (const child of parent.children) {
        if (child !== dropdown && child.popoverTargetElement === dropdown) {
            return child;
        }
    }

    return null;
}

export function applyDropdownPosition(dropdown, invoker) {
    if (!dropdown || !invoker) {
        return;
    }

    const anchor = invoker.getBoundingClientRect();
    const align = dropdown.classList.contains("left") ? "start" : "end";

    dropdown.style.inset = "auto";
    dropdown.style.margin = "0";
    dropdown.style.top = "0px";
    dropdown.style.left = "0px";

    if (
        !dropdown.classList.contains("nowrap")
        && !dropdown.classList.contains("txt-nowrap")
        && !dropdown.classList.contains("autocomplete")
    ) {
        dropdown.style.width = anchor.width + "px";
    }

    const pos = computeDropdownPosition(
        anchor,
        { width: dropdown.offsetWidth, height: dropdown.offsetHeight },
        {
            width: document.documentElement.clientWidth,
            height: document.documentElement.clientHeight,
        },
        { align, gap: 5 },
    );

    dropdown.style.top = pos.top + "px";
    dropdown.style.left = pos.left + "px";
}

function onDropdownToggle(e) {
    if (e.newState != "open" || !e.target?.matches?.(".dropdown[popover]")) {
        return;
    }
    if (supportsAnchorPositioning()) {
        return;
    }

    const dropdown = e.target;
    const invoker = findDropdownInvoker(dropdown, e);
    if (!invoker) {
        return;
    }

    applyDropdownPosition(dropdown, invoker);
    requestAnimationFrame(() => applyDropdownPosition(dropdown, invoker));

    const update = () => applyDropdownPosition(dropdown, invoker);
    const scrollOpts = { capture: true, passive: true };
    window.addEventListener("resize", update);
    document.addEventListener("scroll", update, scrollOpts);

    const onClose = (ev) => {
        if (ev.newState == "open") {
            return;
        }
        window.removeEventListener("resize", update);
        document.removeEventListener("scroll", update, scrollOpts);
        dropdown.removeEventListener("toggle", onClose);
    };
    dropdown.addEventListener("toggle", onClose);
}

if (typeof document !== "undefined") {
    document.addEventListener("toggle", onDropdownToggle, true);
}
