import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { TrayMenu } from "./tray/TrayMenu";
import { SettingsWindow } from "./settings/SettingsWindow";
import { OnboardingWindow } from "./onboarding/OnboardingWindow";
import { UpdateWindow } from "./update/UpdateWindow";
import { CLIWindow } from "./cli/CLIWindow";
import { PostureWindow } from "./posture/PostureWindow";
import { AppService } from "@bindings";
import { report } from "./lib";

// Each native window loads the same page with a different hash route.
const [route] = window.location.hash.replace(/^#\/?/, "").split("?");

function App() {
    switch (route) {
        case "tray":
            return <TrayMenu />;
        case "settings":
            return <SettingsWindow />;
        case "onboarding":
            return <OnboardingWindow />;
        case "cli":
            return <CLIWindow />;
        case "posture":
            return <PostureWindow />;
        case "update":
            return <UpdateWindow />;
        default:
            return null;
    }
}

if (route === "tray") document.documentElement.classList.add("tray");
else document.documentElement.classList.add("mac");
if (route === "onboarding")
    document.documentElement.classList.add("onboarding");

// Tell the backend the page's pixel ratio now and whenever it changes, so on
// Linux it can tell how much WebKit already scales content and zoom only by
// the rest.
function reportPixelRatio() {
    const ratio = window.devicePixelRatio;
    report(AppService.PixelRatio(ratio));
    window
        .matchMedia(`(resolution: ${ratio}dppx)`)
        .addEventListener("change", reportPixelRatio, { once: true });
}
reportPixelRatio();

createRoot(document.getElementById("root")!).render(
    <StrictMode>
        <App />
    </StrictMode>
);
