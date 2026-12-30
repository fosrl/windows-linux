import { useEffect, type ReactNode } from "react";
import appIcon from "../assets/app_icon.svg";
import { cx } from "./controls";

/**
 * The layout of a small single-task window, such as installing an update: the
 * app icon beside a bold title and body, with buttons along the bottom right.
 * Escape runs `onEscape`. With `fill` the body takes the window's height, for a
 * part of it that scrolls.
 */
export function DialogWindow({
    title,
    children,
    buttons,
    onEscape,
    fill
}: {
    title: string;
    children?: ReactNode;
    buttons: ReactNode;
    onEscape: () => void;
    fill?: boolean;
}) {
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            if (e.key === "Escape") onEscape();
        };
        window.addEventListener("keydown", onKey);
        return () => window.removeEventListener("keydown", onKey);
    }, [onEscape]);

    return (
        <div className="flex h-full flex-col px-5 pt-5 pb-4 select-none">
            <div className={cx("flex gap-4", fill && "min-h-0 flex-1")}>
                <img src={appIcon} alt="" className="size-[56px] shrink-0" />
                <div className={cx("min-w-0 flex-1", fill && "flex flex-col")}>
                    <div className="text-[13px] font-bold break-words">
                        {title}
                    </div>
                    {children}
                </div>
            </div>
            <div className="mt-auto flex justify-end gap-2 pt-4">{buttons}</div>
        </div>
    );
}

/** Secondary text under a dialog window's title. */
export function DialogMessage({ children }: { children: ReactNode }) {
    return (
        <div className="mt-1 text-[12px] leading-[16px] break-words text-mac-secondary">
            {children}
        </div>
    );
}
