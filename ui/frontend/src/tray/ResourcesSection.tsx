import {
    createContext,
    useCallback,
    useContext,
    useEffect,
    useMemo,
    useRef,
    useState
} from "react";
import {
    ResourcesService,
    type MenuItem,
    type MenuResources,
    type ResourceRow
} from "@bindings";
import { report, useEvent } from "../lib";
import { Chevron, Spinner, cx } from "../components/controls";

// The tray popup's Resources section, like the macOS menu's
// (PrivateResourcesSection.swift and PrivateResourcesModel.swift): a search
// field and a scrolling list of the private resources the user can reach in
// the current org. Search and paging run on the server; hovering a resource
// opens its details beside the menu.

/** Rows shown before the list scrolls. */
const maxVisibleRows = 8;
const rowHeight = 26;
/** How long typing has to pause before a search is sent. */
const searchDebounceMs = 300;
/** Start loading the next page this many rows before the end. */
const loadAheadRows = 5;

export const resourceSubmenuPrefix = "resource:";

/**
 * The list behind the section. It lives in the tray popup, which stays mounted
 * while hidden, so the search and loaded rows survive closing the menu.
 */
export function useResources(config: MenuResources | undefined) {
    const scope = config?.scope ?? "";
    const active = !!config && !config.collapsed;

    const [query, setQueryState] = useState("");
    const [rows, setRows] = useState<ResourceRow[]>([]);
    const [loading, setLoading] = useState(false);
    const [loadingMore, setLoadingMore] = useState(false);
    const [error, setError] = useState("");
    // The search the shown rows belong to, trimmed; null until the first load.
    const [loadedQuery, setLoadedQuery] = useState<string | null>(null);
    // The most rows the list has shown since the menu opened. The list keeps
    // that height while searching, so the menu doesn't shrink and jump around.
    const [reservedRows, setReservedRows] = useState(0);

    const generation = useRef(0);
    const scopeRef = useRef(scope);
    const queryRef = useRef(query);
    // The search the latest first-page load was started for.
    const requestedQuery = useRef<string | null>(null);
    const nextPage = useRef(1);
    const hasMore = useRef(false);
    const busy = useRef(false);
    const debounce = useRef<number | undefined>(undefined);
    const errorRef = useRef("");

    const load = useCallback((replace: boolean) => {
        if (!scopeRef.current) return;
        const gen = ++generation.current;
        const q = queryRef.current.trim();
        busy.current = true;
        if (replace) {
            requestedQuery.current = q;
            setLoading(true);
            setLoadingMore(false);
        } else {
            setLoadingMore(true);
        }
        const page = replace ? 1 : nextPage.current;
        report(
            ResourcesService.List(q, page)
                .then((result) => {
                    // A newer load, or another org, has taken over.
                    if (
                        gen !== generation.current ||
                        result.scope !== scopeRef.current
                    )
                        return;
                    const items = result.items ?? [];
                    if (result.error && (replace || items.length === 0)) {
                        errorRef.current = result.error;
                        setError(result.error);
                    } else {
                        errorRef.current = "";
                        setError("");
                    }
                    if (!result.error || items.length > 0) {
                        setRows((prev) => {
                            if (replace) return items;
                            // Resources added or removed between page loads shift the pages, so skip repeats.
                            const seen = new Set(prev.map((r) => r.key));
                            return [
                                ...prev,
                                ...items.filter((r) => !seen.has(r.key))
                            ];
                        });
                        nextPage.current = result.nextPage;
                        hasMore.current = result.hasMore;
                    }
                    if (replace) setLoadedQuery(q);
                })
                .finally(() => {
                    if (gen !== generation.current) return;
                    busy.current = false;
                    setLoading(false);
                    setLoadingMore(false);
                })
        );
    }, []);

    const reset = useCallback(() => {
        generation.current++;
        window.clearTimeout(debounce.current);
        busy.current = false;
        queryRef.current = "";
        requestedQuery.current = null;
        nextPage.current = 1;
        hasMore.current = false;
        errorRef.current = "";
        setQueryState("");
        setRows([]);
        setLoading(false);
        setLoadingMore(false);
        setError("");
        setLoadedQuery(null);
        setReservedRows(0);
    }, []);

    // A new org, user or server starts over with an empty search.
    useEffect(() => {
        if (scopeRef.current === scope) return;
        scopeRef.current = scope;
        reset();
    }, [scope, reset]);

    // Load when the section shows: first appearance, a new org, or unfolding it.
    useEffect(() => {
        if (active && scope) load(true);
    }, [active, scope, load]);

    // Opening the menu reloads the current search, so it shows fresh results.
    const shownRows = Math.min(
        rows.length + (loadingMore ? 1 : 0),
        maxVisibleRows
    );
    const shownRowsRef = useRef(shownRows);
    shownRowsRef.current = shownRows;
    useEffect(() => {
        setReservedRows((reserved) => Math.max(reserved, shownRows));
    }, [shownRows]);

    useEvent<unknown>("tray:open", () => {
        // A new opening sizes the list afresh, from the rows it shows now. Not from
        // zero: the rows don't change on opening, so nothing would raise it again
        // and the first search would shrink the list.
        setReservedRows(shownRowsRef.current);
        if (active && scopeRef.current) load(true);
    });

    // Folding the section starts the reserved height over too.
    useEffect(() => {
        if (!active) setReservedRows(shownRowsRef.current);
    }, [active]);

    const setQuery = useCallback(
        (value: string) => {
            queryRef.current = value;
            setQueryState(value);
            window.clearTimeout(debounce.current);
            debounce.current = window.setTimeout(() => {
                if (value.trim() !== requestedQuery.current || errorRef.current)
                    load(true);
            }, searchDebounceMs);
        },
        [load]
    );

    /** Drops the server's cached results first (kept up to a minute), then reloads. */
    const refresh = useCallback(() => {
        if (!scopeRef.current) return;
        const gen = ++generation.current;
        window.clearTimeout(debounce.current);
        busy.current = true;
        setLoading(true);
        report(
            ResourcesService.Refresh().finally(() => {
                if (gen === generation.current) load(true);
            })
        );
    }, [load]);

    /** Fetches the next page once a row near the end comes into view. */
    const loadMoreIfNeeded = useCallback(
        (lastVisibleIndex: number, count: number) => {
            if (!hasMore.current || busy.current) return;
            if (lastVisibleIndex >= count - loadAheadRows) load(false);
        },
        [load]
    );

    // Fill the visible list. A server that can't filter by type can return pages
    // of public resources only, which leave nothing on screen to scroll to.
    useEffect(() => {
        if (
            !loading &&
            !loadingMore &&
            !error &&
            hasMore.current &&
            rows.length < maxVisibleRows
        )
            load(false);
    }, [loading, loadingMore, error, rows.length, load]);

    return {
        query,
        setQuery,
        rows,
        loading,
        loadingMore,
        error,
        loadedQuery,
        // Read in render, so the list never draws shorter than it has been.
        reservedRows: Math.max(reservedRows, shownRows),
        refresh,
        loadMoreIfNeeded
    };
}

export type ResourcesModel = ReturnType<typeof useResources>;

/** What the section needs from the tray popup around it. */
export type ResourcesContextValue = {
    model: ResourcesModel;
    config: MenuResources;
    /** The resource whose details are open, as a submenu ID. */
    openSubmenu?: string;
    /** The one to show as selected: not while the pointer is leaving it. */
    selectedSubmenu?: string;
    onOpenSubmenu: (
        item: MenuItem,
        el: HTMLElement,
        immediate: boolean
    ) => void;
    closeSubmenus: () => void;
};

export const ResourcesContext = createContext<ResourcesContextValue | null>(
    null
);

const menuItem = (r: Partial<MenuItem>): MenuItem => ({
    id: "",
    kind: "item",
    label: "",
    enabled: true,
    checked: false,
    checkable: false,
    loading: false,
    dot: "",
    icon: "",
    inset: false,
    value: "",
    ...r
});

/** The resource rows as menu items, each opening its details. */
export function useResourceMenuItems(
    model: ResourcesModel,
    config: MenuResources | undefined
) {
    return useMemo(
        () =>
            config
                ? model.rows.map((r) =>
                      menuItem({
                          id: resourceSubmenuPrefix + r.key,
                          kind: "submenu",
                          label: r.name,
                          items: resourceDetail(r, config)
                      })
                  )
                : [],
        [model.rows, config]
    );
}

/** Details for one resource: its type, address, labels, sites and actions. */
function resourceDetail(r: ResourceRow, config: MenuResources): MenuItem[] {
    const detail = (label: string, value: string) =>
        menuItem({
            kind: "detail",
            label,
            value: value || "—",
            enabled: false
        });
    const items: MenuItem[] = [
        menuItem({ kind: "header", label: r.name, enabled: false }),
        detail("Type", r.modeLabel),
        detail("Address", r.address)
    ];
    const labels = r.labels ?? [];
    if (labels.length) items.push(detail("Labels", labels.join(", ")));

    items.push(menuItem({ kind: "separator", enabled: false }));
    const sites = r.sites ?? [];
    const summary =
        r.siteCount === 0
            ? "Sites"
            : `${r.siteCount === 1 ? "1 Site" : `${r.siteCount} Sites`} · ${r.onlineSiteCount} Online`;
    items.push(menuItem({ kind: "header", label: summary, enabled: false }));
    if (r.siteCount === 0)
        items.push(
            menuItem({ kind: "label", label: "No sites", enabled: false })
        );
    sites.forEach((s, i) =>
        items.push(
            menuItem({
                id: `site-${r.key}-${i}`,
                kind: "site",
                label: s.name,
                dot: s.online ? "green" : "gray",
                enabled: false
            })
        )
    );
    if (r.siteCount > sites.length)
        items.push(
            menuItem({
                kind: "label",
                label: `and ${r.siteCount - sites.length} more`,
                enabled: false
            })
        );

    if (r.exitNodeId) {
        const inUse = config.activeExitNodeId === r.exitNodeId;
        items.push(
            menuItem({ kind: "separator", enabled: false }),
            menuItem({
                id: `resource.exitNode:${r.key}`,
                label: inUse ? "Stop Using as Exit Node" : "Use as Exit Node",
                checkable: true,
                checked: inUse,
                enabled: config.exitNodeChangeable
            })
        );
    }

    const actions: MenuItem[] = [];
    if (r.canOpen)
        actions.push(
            menuItem({ id: `resource.open:${r.key}`, label: "Open in Browser" })
        );
    if (r.canCopySsh)
        actions.push(
            menuItem({
                id: `resource.copySSH:${r.key}`,
                label: "Copy SSH Command"
            })
        );
    if (r.canCopyAddress)
        actions.push(
            menuItem({
                id: `resource.copyAddress:${r.key}`,
                label: "Copy Address"
            })
        );
    if (actions.length)
        items.push(menuItem({ kind: "separator", enabled: false }), ...actions);
    return items;
}

/** The section itself, rendered in place of the menu's "resources" row. */
export function ResourcesSection({ onHoverRow }: { onHoverRow: () => void }) {
    const ctx = useContext(ResourcesContext);
    // Folding shows at once; the saved setting catches up through the menu state.
    const [collapsed, setCollapsed] = useState(ctx?.config.collapsed ?? false);
    const configCollapsed = ctx?.config.collapsed;
    useEffect(() => {
        if (configCollapsed !== undefined) setCollapsed(configCollapsed);
    }, [configCollapsed]);
    if (!ctx) return null;
    const { model } = ctx;

    const toggle = () => {
        ctx.closeSubmenus();
        setCollapsed(!collapsed);
        report(ResourcesService.SetCollapsed(!collapsed));
    };

    return (
        <div>
            {/* The header, the search field and the list each count as another row, so
          moving between them closes a resource's details like any other row. */}
            <div
                role="button"
                aria-expanded={!collapsed}
                title={collapsed ? "Show Resources" : "Hide Resources"}
                onClick={toggle}
                onMouseEnter={onHoverRow}
                className="group flex min-h-[26px] cursor-default items-center gap-2 pt-1 pr-[10px] pl-[10px]"
            >
                <span className="min-w-0 flex-1 truncate font-semibold text-mac-secondary">
                    Resources
                </span>
                {!collapsed &&
                    (model.loading ? (
                        <span className="flex size-[14px] items-center justify-center">
                            <Spinner size={11} />
                        </span>
                    ) : (
                        <button
                            type="button"
                            title="Refresh Resources"
                            aria-label="Refresh Resources"
                            onClick={(e) => {
                                e.stopPropagation();
                                ctx.closeSubmenus();
                                model.refresh();
                            }}
                            className="flex size-[14px] items-center justify-center text-mac-secondary group-hover:text-mac-label"
                        >
                            <RefreshIcon />
                        </button>
                    ))}
                {/* As wide as the rows' chevrons, so it lines up with them. */}
                <span
                    className="flex h-[14px] w-[7px] items-center justify-center text-mac-secondary transition-transform duration-150 group-hover:text-mac-label"
                    style={{
                        transform: collapsed ? undefined : "rotate(90deg)"
                    }}
                >
                    <DisclosureChevron />
                </span>
            </div>
            {!collapsed && (
                <>
                    <div onMouseEnter={onHoverRow}>
                        <SearchField
                            value={model.query}
                            onChange={model.setQuery}
                        />
                    </div>
                    {/* Its rows open their own details, which replaces this. */}
                    <div onMouseEnter={onHoverRow}>
                        <ResourcesList />
                    </div>
                </>
            )}
        </div>
    );
}

function ResourcesList() {
    const ctx = useContext(ResourcesContext)!;
    const { model } = ctx;
    const items = useResourceMenuItems(model, ctx.config);
    const scrollRef = useRef<HTMLDivElement>(null);

    if (items.length === 0) {
        let text = "No private resources";
        let warning = false;
        if (model.loading || model.loadedQuery === null) text = "Loading…";
        else if (model.error) {
            text = model.error;
            warning = true;
        } else if (model.loadedQuery)
            text = `No private resources match “${model.loadedQuery}”.`;
        // Keeps the height the list had, with the message at the top.
        return (
            <div
                className="flex min-h-[26px] items-baseline gap-[6px] px-[10px] py-1 text-mac-secondary"
                style={{
                    minHeight: model.reservedRows * rowHeight || undefined
                }}
            >
                {warning && <WarningIcon />}
                <span className="min-w-0 break-words">{text}</span>
            </div>
        );
    }

    const count = items.length + (model.loadingMore ? 1 : 0);
    const onScroll = () => {
        // A submenu opened from a row would stay put while its row scrolls away.
        if (ctx.openSubmenu?.startsWith(resourceSubmenuPrefix))
            ctx.closeSubmenus();
        const el = scrollRef.current;
        if (!el) return;
        const lastVisible =
            Math.floor((el.scrollTop + el.clientHeight) / rowHeight) - 1;
        model.loadMoreIfNeeded(lastVisible, model.rows.length);
    };

    return (
        <div
            ref={scrollRef}
            data-resources-list
            onScroll={onScroll}
            className="overflow-y-auto transition-opacity duration-150"
            style={{
                height:
                    Math.max(
                        Math.min(count, maxVisibleRows),
                        model.reservedRows
                    ) * rowHeight,
                opacity: model.loading ? 0.5 : 1
            }}
        >
            {items.map((item, i) => {
                const row = model.rows[i];
                const open = ctx.selectedSubmenu === item.id;
                return (
                    <div
                        key={item.id}
                        role="menuitem"
                        aria-haspopup
                        onMouseEnter={(e) =>
                            ctx.onOpenSubmenu(item, e.currentTarget, false)
                        }
                        onClick={(e) =>
                            ctx.onOpenSubmenu(item, e.currentTarget, true)
                        }
                        className={cx(
                            "flex h-[26px] items-center gap-2 rounded-[6px] px-[10px] whitespace-nowrap hover:bg-mac-menu-hover",
                            open && "bg-mac-menu-hover"
                        )}
                    >
                        <span className="flex w-[14px] shrink-0 items-center justify-center text-mac-secondary">
                            <ModeIcon mode={row?.mode ?? ""} />
                        </span>
                        <span className="min-w-0 flex-1 truncate">
                            {item.label}
                        </span>
                        <Chevron />
                    </div>
                );
            })}
            {model.loadingMore && (
                <div className="flex h-[26px] items-center justify-center">
                    <Spinner size={12} />
                </div>
            )}
        </div>
    );
}

/** A rounded search field styled to sit among menu rows. */
function SearchField({
    value,
    onChange
}: {
    value: string;
    onChange: (v: string) => void;
}) {
    return (
        <div className="mx-[4px] mb-[4px] flex h-[26px] items-center gap-[6px] rounded-[6px] bg-mac-fill px-2">
            <svg
                viewBox="0 0 14 14"
                className="size-[12px] shrink-0 text-mac-secondary"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.6"
                aria-hidden
            >
                <circle cx="6" cy="6" r="4.25" />
                <path d="M9.2 9.2l3.3 3.3" strokeLinecap="round" />
            </svg>
            <input
                type="text"
                value={value}
                onChange={(e) => onChange(e.target.value)}
                placeholder="Search resources"
                aria-label="Search resources"
                spellCheck={false}
                autoComplete="off"
                className="min-w-0 flex-1 bg-transparent text-[13px] text-mac-label outline-none placeholder:text-mac-tertiary"
            />
            {value && (
                <button
                    type="button"
                    title="Clear Search"
                    aria-label="Clear Search"
                    onClick={() => onChange("")}
                    className="flex shrink-0 items-center text-mac-secondary hover:text-mac-label"
                >
                    <svg
                        viewBox="0 0 14 14"
                        className="size-[13px]"
                        aria-hidden
                    >
                        <circle
                            cx="7"
                            cy="7"
                            r="6.5"
                            fill="currentColor"
                            opacity="0.55"
                        />
                        <path
                            d="M4.8 4.8l4.4 4.4M9.2 4.8l-4.4 4.4"
                            stroke="var(--color-mac-menu)"
                            strokeWidth="1.4"
                            strokeLinecap="round"
                        />
                    </svg>
                </button>
            )}
        </div>
    );
}

function DisclosureChevron() {
    return (
        <svg
            viewBox="0 0 8 12"
            className="h-[11px] w-[7px] shrink-0"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
        >
            <path
                d="M2 2l4 4-4 4"
                strokeLinecap="round"
                strokeLinejoin="round"
            />
        </svg>
    );
}

function RefreshIcon() {
    return (
        <svg
            viewBox="0 0 14 14"
            className="size-[12px]"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.7"
            aria-hidden
        >
            <path d="M11.5 7a4.5 4.5 0 1 1-1.3-3.2" strokeLinecap="round" />
            <path
                d="M11.2 1.8v2.6H8.6"
                strokeLinecap="round"
                strokeLinejoin="round"
            />
        </svg>
    );
}

function WarningIcon() {
    return (
        <svg
            viewBox="0 0 14 13"
            className="mt-[3px] h-[12px] w-[13px] shrink-0 self-start text-mac-warning"
            aria-hidden
        >
            <path
                fill="currentColor"
                d="M5.7 1.2a1.5 1.5 0 0 1 2.6 0l5 8.8A1.5 1.5 0 0 1 12 12.2H2A1.5 1.5 0 0 1 .7 10zM6.3 4.3v3.4h1.4V4.3zm0 4.6v1.4h1.4V8.9z"
            />
        </svg>
    );
}

/** A small symbol for each private resource mode, like the macOS menu's. */
function ModeIcon({ mode }: { mode: string }) {
    const common = {
        viewBox: "0 0 14 14",
        className: "size-[13px]",
        fill: "none",
        stroke: "currentColor",
        strokeWidth: 1.3,
        "aria-hidden": true
    } as const;
    switch (mode) {
        case "host":
            return (
                <svg {...common}>
                    <rect x="1.75" y="2" width="10.5" height="4.25" rx="1" />
                    <rect x="1.75" y="7.75" width="10.5" height="4.25" rx="1" />
                    <path
                        d="M4 4.1h.01M4 9.9h.01"
                        strokeWidth="1.8"
                        strokeLinecap="round"
                    />
                </svg>
            );
        case "cidr":
            return (
                <svg {...common}>
                    <circle cx="7" cy="2.75" r="1.5" />
                    <circle cx="2.75" cy="11.25" r="1.5" />
                    <circle cx="11.25" cy="11.25" r="1.5" />
                    <path
                        d="M7 4.25v3M7 7.25 3.75 10M7 7.25 10.25 10"
                        strokeLinecap="round"
                    />
                </svg>
            );
        case "http":
            return (
                <svg {...common}>
                    <circle cx="7" cy="7" r="5.5" />
                    <ellipse cx="7" cy="7" rx="2.4" ry="5.5" />
                    <path d="M1.5 7h11" />
                </svg>
            );
        case "ssh":
            return (
                <svg {...common}>
                    <rect x="1.5" y="2.25" width="11" height="9.5" rx="1.5" />
                    <path
                        d="M4 5.5l2 1.5-2 1.5M7.5 9h2.5"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                    />
                </svg>
            );
        case "inference":
            return (
                <svg {...common}>
                    <path
                        d="M6 1.75l1.1 3.15L10.25 6 7.1 7.1 6 10.25 4.9 7.1 1.75 6 4.9 4.9z"
                        strokeLinejoin="round"
                    />
                    <path
                        d="M10.75 9.25l.45 1.3 1.3.45-1.3.45-.45 1.3-.45-1.3-1.3-.45 1.3-.45z"
                        strokeLinejoin="round"
                    />
                </svg>
            );
        case "gateway":
            return (
                <svg {...common}>
                    <path
                        d="M7 12.5V7.5M7 7.5 3 3.5M7 7.5l4-4"
                        strokeLinecap="round"
                    />
                    <path
                        d="M3 6V3.5h2.5M11 6V3.5H8.5"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                    />
                </svg>
            );
        default:
            return (
                <svg {...common}>
                    <path
                        d="M7 1.5l5 2.75v5.5L7 12.5 2 9.75v-5.5z"
                        strokeLinejoin="round"
                    />
                    <path
                        d="M2 4.25 7 7l5-2.75M7 7v5.5"
                        strokeLinejoin="round"
                    />
                </svg>
            );
    }
}
