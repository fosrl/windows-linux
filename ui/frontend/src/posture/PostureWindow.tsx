import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
    PostureService,
    type PostureCheckRow,
    type PostureInfo
} from "@bindings";
import { Button, Spinner } from "../components/controls";
import { DialogMessage, DialogWindow } from "../components/dialog";
import { report, useEvent } from "../lib";

const close = () => report(PostureService.Close());

/**
 * Shown when the organization refuses this device because of its security
 * settings: what it doesn't meet, how to fix it, and a button to try again.
 */
export function PostureWindow() {
    const [info, setInfo] = useState<PostureInfo | null>(null);
    const list = useRef<HTMLDivElement>(null);

    useEffect(() => {
        report(PostureService.State().then(setInfo));
    }, []);
    useEvent<PostureInfo>("posture:state", setInfo);

    // Fit the window to the list. Past the window's maximum height the list scrolls.
    const checks = info?.checks;
    useLayoutEffect(() => {
        const el = list.current;
        if (!el || !checks?.length) return;
        const by = Math.ceil(
            (el.firstElementChild as HTMLElement).offsetHeight - el.clientHeight
        );
        if (by !== 0) report(PostureService.Grow(by));
    }, [checks]);

    if (!info) return null;

    return (
        <DialogWindow
            fill
            title="This device can’t connect yet"
            onEscape={close}
            buttons={
                <>
                    {info.busy && (
                        <span className="mr-auto self-center">
                            <Spinner />
                        </span>
                    )}
                    <Button onClick={close}>Close</Button>
                    <Button
                        variant="prominent"
                        disabled={info.busy}
                        onClick={() => report(PostureService.Retry())}
                        autoFocus
                    >
                        Check Again and Connect
                    </Button>
                </>
            }
        >
            <DialogMessage>
                It doesn’t meet your organization’s security requirements. Fix
                the following, then try again.
            </DialogMessage>
            <div ref={list} className="mt-3 min-h-0 flex-1 overflow-y-auto">
                <div className="flex flex-col gap-3 pb-1">
                    {checks?.map((check) => (
                        <Check key={check.id} check={check} />
                    ))}
                </div>
            </div>
        </DialogWindow>
    );
}

function Check({ check }: { check: PostureCheckRow }) {
    return (
        <div className="flex gap-2">
            <StatusIcon unknown={check.unknown} />
            <div className="min-w-0 flex-1">
                <div className="text-[13px] leading-[16px] font-medium">
                    {check.label}
                </div>
                <div className="mt-0.5 text-[12px] leading-[16px] break-words text-mac-secondary select-text">
                    {check.message}
                </div>
                {check.settingsLabel && (
                    <Button
                        size="small"
                        className="mt-1.5"
                        onClick={() =>
                            report(PostureService.OpenSettings(check.id))
                        }
                    >
                        {check.settingsLabel}
                    </Button>
                )}
            </div>
        </div>
    );
}

/** A filled circle with an X, or a question mark when the check couldn't be read. */
function StatusIcon({ unknown }: { unknown: boolean }) {
    return (
        <svg
            viewBox="0 0 16 16"
            role="img"
            aria-label={unknown ? "Couldn’t be checked" : "Not met"}
            className={`size-4 shrink-0 ${unknown ? "text-mac-secondary" : "text-mac-danger"}`}
        >
            <circle cx="8" cy="8" r="7" fill="currentColor" />
            <path
                d={
                    unknown
                        ? "M6.1 6.3a1.9 1.9 0 1 1 2.8 1.7c-.6.3-.9.6-.9 1.2M8 11.4v.1"
                        : "M5.6 5.6l4.8 4.8M10.4 5.6l-4.8 4.8"
                }
                fill="none"
                stroke="white"
                strokeWidth="1.5"
                strokeLinecap="round"
            />
        </svg>
    );
}
