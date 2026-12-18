import { useRef, useState } from "react";
import type { MatchDomainEntry, SettingsResult } from "@bindings";
import {
    Button,
    Checkbox,
    Sheet,
    TextField,
    WarningBox
} from "../components/controls";

/**
 * A row being edited. Servers stay as typed until the sheet is saved.
 *
 * The sheet offers one checkbox, Send Over Tunnel: checked sends the queries
 * through the tunnel (tunnel true), unchecked follows the DNS Over Tunnel
 * setting (tunnel null). Sending over the local network (tunnel false) can only
 * be set in the config file for now; such a row shows unchecked and keeps false
 * unless the box is checked. The box only applies to the row's own servers, so
 * it's off and can't be checked while the row has none.
 */
type Draft = {
    id: number;
    domain: string;
    servers: string;
    overTunnel: boolean;
    tunnel: boolean | null;
};

/** Splits typed servers on commas and whitespace. */
function serversOf(row: Draft): string[] {
    return row.servers.split(/[\s,]+/).filter(Boolean);
}

function tunnelOf(row: Draft): boolean | null {
    if (row.overTunnel && serversOf(row).length > 0) return true;
    return row.tunnel === false ? false : null;
}

/** A red circle with a minus, like macOS's minus.circle.fill. */
function RemoveIcon() {
    return (
        <svg viewBox="0 0 16 16" className="h-4 w-4" aria-hidden>
            <circle cx="8" cy="8" r="8" className="fill-mac-danger" />
            <rect
                x="4"
                y="7.25"
                width="8"
                height="1.5"
                rx="0.75"
                fill="white"
            />
        </svg>
    );
}

/** The row's summary on the Connection tab. */
export function matchDomainsSummary(entries: MatchDomainEntry[] | null) {
    const count = entries?.length ?? 0;
    if (count === 0) return "All names";
    if (count === 1) return entries![0].domain;
    return `${count} names`;
}

/**
 * Edits the match domains: the names the DNS proxy resolves, each with
 * optional DNS servers of its own and whether to reach them through the tunnel.
 * Other names go to the system's DNS servers.
 */
export function MatchDomainsSheet({
    initial,
    onSave,
    onClose
}: {
    initial: MatchDomainEntry[];
    onSave: (entries: MatchDomainEntry[]) => Promise<SettingsResult>;
    onClose: () => void;
}) {
    const nextId = useRef(0);
    const draft = (
        domain = "",
        servers = "",
        tunnel: boolean | null = null
    ): Draft => ({
        id: nextId.current++,
        domain,
        servers,
        overTunnel: tunnel === true,
        tunnel: tunnel ?? null
    });
    const [rows, setRows] = useState<Draft[]>(() =>
        initial.map((e) =>
            draft(e.domain, (e.servers ?? []).join(", "), e.tunnel)
        )
    );
    const [error, setError] = useState("");
    const [busy, setBusy] = useState(false);

    const update = (id: number, patch: Partial<Draft>) => {
        setRows((rows) =>
            rows.map((row) => (row.id === id ? { ...row, ...patch } : row))
        );
        setError("");
    };
    const remove = (id: number) => {
        setRows((rows) => rows.filter((row) => row.id !== id));
        setError("");
    };

    const save = async () => {
        setBusy(true);
        try {
            const entries: MatchDomainEntry[] = rows.map((row) => ({
                domain: row.domain.trim(),
                servers: serversOf(row),
                tunnel: tunnelOf(row)
            }));
            const result = await onSave(entries);
            if (result.field === "matchDomains" && result.error)
                setError(result.error);
            else onClose();
        } catch (err) {
            console.error(err);
        } finally {
            setBusy(false);
        }
    };

    return (
        <Sheet
            width={700}
            onCancel={onClose}
            onSubmit={save}
            footer={
                <>
                    <Button
                        onClick={() => setRows((rows) => [...rows, draft()])}
                    >
                        Add Name
                    </Button>
                    <div className="flex-1" />
                    <Button onClick={onClose}>Cancel</Button>
                    <Button type="submit" variant="prominent" disabled={busy}>
                        Done
                    </Button>
                </>
            }
        >
            <div className="flex flex-col gap-1">
                <div className="text-[13px] font-semibold">
                    Match and Route Names
                </div>
                <div className="text-[11px] leading-[14px] text-mac-secondary">
                    List the names Pangolin should look up, and optionally the
                    DNS servers to ask for each one. If the list is empty,
                    Pangolin looks up every name.
                </div>
            </div>

            <WarningBox title="How lookups are routed">
                <ul className="list-disc space-y-0.5 pl-3.5">
                    <li>
                        If no names are entered below, all names are captured by
                        Pangolin and routed to the upstream servers (default
                        configuration). If names are entered, a name that
                        doesn't match any name here skips Pangolin and goes to
                        your computer's own DNS servers.
                    </li>
                    <li>
                        Names are checked top to bottom, and the first match is
                        used.
                    </li>
                    <li>
                        To give a name more than one DNS server, separate them
                        with commas, like{" "}
                        <span className="font-mono">10.0.0.53, 10.0.0.54</span>.
                        A name with no DNS servers uses the Primary and
                        Secondary Upstream DNS Servers.
                    </li>
                    <li>
                        Send Over Tunnel sends lookups to that name's DNS
                        servers through the tunnel, so it needs at least one
                        server. Left unchecked, the name follows the DNS Over
                        Tunnel setting. Servers reached through the tunnel must
                        be IPv4 addresses that a Pangolin resource covers.
                    </li>
                    <li>
                        <span className="font-mono">*</span> matches any
                        characters, so{" "}
                        <span className="font-mono">*.corp.internal</span>{" "}
                        matches{" "}
                        <span className="font-mono">vpn.corp.internal</span> but
                        not <span className="font-mono">corp.internal</span>{" "}
                        itself.
                    </li>
                    <li>
                        <span className="font-mono">?</span> matches exactly one
                        character, so{" "}
                        <span className="font-mono">host-0?.corp.internal</span>{" "}
                        matches{" "}
                        <span className="font-mono">host-01.corp.internal</span>{" "}
                        but not{" "}
                        <span className="font-mono">host-10.corp.internal</span>
                        .
                    </li>
                </ul>
            </WarningBox>

            {rows.length === 0 ? (
                <div className="py-3 text-center text-[13px] text-mac-secondary">
                    All names
                </div>
            ) : (
                // The padding, offset by the negative margin, keeps the
                // fields' focus rings inside the scrolling area.
                <div className="-m-[3px] flex max-h-[306px] flex-col gap-1.5 overflow-y-auto p-[3px]">
                    <div className="grid grid-cols-[1.1fr_1.3fr_auto_auto] gap-x-2 px-0.5 text-[11px] text-mac-secondary">
                        <span>Name</span>
                        <span>DNS Servers</span>
                        <span className="w-[130px]" />
                        <span className="w-[22px]" />
                    </div>
                    {rows.map((row) => (
                        <div
                            key={row.id}
                            className="grid grid-cols-[1.1fr_1.3fr_auto_auto] items-center gap-x-2"
                        >
                            <TextField
                                aria-label="Name"
                                autoFocus={
                                    row.domain === "" &&
                                    row.id === rows[rows.length - 1].id
                                }
                                value={row.domain}
                                placeholder="*.corp.internal"
                                onChange={(e) =>
                                    update(row.id, { domain: e.target.value })
                                }
                            />
                            <TextField
                                aria-label="DNS servers"
                                value={row.servers}
                                placeholder="Upstream DNS servers"
                                onChange={(e) =>
                                    update(row.id, { servers: e.target.value })
                                }
                            />
                            <div className="w-[130px]">
                                <Checkbox
                                    title="Send Over Tunnel"
                                    disabled={serversOf(row).length === 0}
                                    checked={
                                        row.overTunnel &&
                                        serversOf(row).length > 0
                                    }
                                    onChange={(overTunnel) =>
                                        update(row.id, { overTunnel })
                                    }
                                />
                            </div>
                            <button
                                type="button"
                                className="flex h-[22px] w-[22px] items-center justify-center rounded-full enabled:active:brightness-90"
                                aria-label={`Remove ${row.domain || "name"}`}
                                title={`Remove ${row.domain || "name"}`}
                                onClick={() => remove(row.id)}
                            >
                                <RemoveIcon />
                            </button>
                        </div>
                    ))}
                </div>
            )}

            {error && (
                <div className="text-[11px] text-mac-danger">{error}</div>
            )}
        </Sheet>
    );
}
