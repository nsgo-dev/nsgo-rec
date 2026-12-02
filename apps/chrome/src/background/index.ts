// The service worker: it coordinates recording and holds no media (ARCHITECTURE.md, Chrome extension). The recording state machine comes with the recording milestone (#43).
import { REC } from "../shared/colors";

// The badge shows the countdown and the recording's time on the rec color. Chrome keeps the action's settings only while the worker's profile is loaded, so they are set again on every startup.
function setUpBadge(): void {
  void chrome.action.setBadgeBackgroundColor({ color: REC });
  void chrome.action.setBadgeTextColor({ color: "#FFFFFF" });
}

chrome.runtime.onInstalled.addListener(setUpBadge);
chrome.runtime.onStartup.addListener(setUpBadge);
