# Chrome Web Store listing

What to enter in the Chrome Web Store Developer Dashboard for Reel for Chrome, kept with the code so a change to the extension and its listing go together. `tests/unit/store.test.ts` checks it against the manifest: a justification for every permission and no other, the name and summary as the extension's English messages, and the privacy policy's address. The images come from `bun run store` (`tools/store.ts`), which writes them to `artifacts/store/`; `chrome.yml`'s extension job, which every release runs, uploads them as the `reel-chrome-store-<version>` artifact beside the tested zip, which the release publishes.

The dashboard takes the name and the summary from the package itself, in each of its 16 languages (`_locales/<code>/messages.json`, built from `locales/`). The description below is the English one; the other languages show it too until they get their own.

## Store listing

- **Name**: Reel - Screen Recorder
- **Summary**: Record your tab, window or screen to a video or GIF file.
- **Category**: Tools
- **Language**: English (the package carries 16)
- **Homepage**: https://reel.nsgo.dev/
- **Support**: https://github.com/nsgo-dev/reel-app/issues

### Description

Reel records your browser tab, a window or your whole screen, right in Chrome, and saves it as a WebM, MP4 or GIF file. No account, no upload, no watermark.

Record
- The current tab in one click, or with Alt+Shift+E, without a picker. Its sound keeps playing while it is recorded.
- A window or the whole screen through Chrome's own picker, with the system's sound where Chrome offers it.
- Your microphone, mixed with the tab's or system's sound, when you turn it on.
- An optional 3 or 5 second countdown on the toolbar icon, which then shows the recording's time.

Edit and save
- Trim the start and end on a timeline, by dragging or with the keyboard.
- Save as WebM, MP4 (H.264) or an animated GIF at 10, 15 or 24 fps and 25 to 100% of the size, with the file's size shown before you save.
- Files go to Reel in your Downloads folder, named for when you recorded, or wherever Save As puts them.

Private by design
- Recordings stay on your computer. Reel makes no network requests and collects nothing.
- A recording is written to disk every second, so a crash keeps what was recorded, and the popup offers to recover it.
- Unsaved recordings are deleted after a day.

In 16 languages: English, Simplified and Traditional Chinese, Japanese, Korean, Spanish, Brazilian Portuguese, French, German, Russian, Italian, Turkish, Indonesian, Vietnamese, Thai and Polish.

What it does not do: Chrome does not let extensions record its own pages (chrome://), the Chrome Web Store or other extensions; a window or screen has to be picked again for every recording; and a recording of the screen cannot leave out Reel's own popup. Reel for Chrome has no region selection, zoom or click highlights; the desktop app, Reel for macOS, Windows and Linux, has them.

Reel is free and open source under the Apache-2.0 license: https://github.com/nsgo-dev/reel-app

### Images

| File (`artifacts/store/`) | Dashboard field | Size |
| --- | --- | --- |
| `screenshot-1-popup.png` | Screenshot | 1280×800 |
| `screenshot-2-editor.png` | Screenshot | 1280×800 |
| `screenshot-3-gif.png` | Screenshot | 1280×800 |
| `screenshot-4-settings.png` | Screenshot | 1280×800 |
| `promo-small.png` | Small promo tile | 440×280 |
| `icon-128.png` | Store icon (the package's own `icons/icon-128.png`) | 128×128 |

## Privacy practices

### Single purpose

Record your tab, window or screen to a video or GIF file.

### Permission justifications

| Permission | Justification |
| --- | --- |
| `tabCapture` | Records the current tab, with its sound, after the user clicks the toolbar button, the popup's Start button or the recording shortcut. Nothing is captured otherwise, and nothing leaves the computer. |
| `activeTab` | Lets tabCapture record only the tab the user invoked the extension on (the button or the shortcut); the extension never reads or changes the page. |
| `offscreen` | An offscreen document holds the recording (the captured stream, the sound mixing and MediaRecorder), because the service worker cannot hold media streams; it is closed when the recording ends. |
| `storage` | Keeps the user's settings (countdown, sound, quality, format, language) and the recording's state while it runs. |
| `unlimitedStorage` | Recordings are written to the extension's private file storage one second at a time until the user saves them; without it a long recording could be evicted or stopped by the storage quota. Unsaved recordings are deleted after a day. |
| `downloads` | Saves the user's exported video or GIF to Downloads/Reel (or where Save As puts it), and opens its folder when the user clicks Show in folder. |

### Remote code

No, I am not using remote code. Every script is in the package; the content security policy is Manifest V3's default.

### Data usage

The extension collects none of the listed kinds of user data: no personally identifiable information, health, financial, authentication, personal communications, location, web history, user activity or website content. Recordings, their titles and the settings stay on the user's computer and are never transmitted.

- I do not sell or transfer user data to third parties, outside of the approved use cases.
- I do not use or transfer user data for purposes that are unrelated to my item's single purpose.
- I do not use or transfer user data to determine creditworthiness or for lending purposes.

### Privacy policy

https://reel.nsgo.dev/privacy/
