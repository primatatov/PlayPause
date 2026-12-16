🇷🇺 [Читать на русском](README.ru.md)

# PlayPause

A lightweight CLI utility for Windows 10/11 (written purely in standard Go with zero external dependencies) to control system volume and media playback from the command line, in the background, and at Windows startup.

The main goal is to automatically mute speakers and pause active media players or browsers upon Bluetooth headphones disconnection (e.g., when walking out of range at night) without leaking sound to the speakers and without accidentally resuming playback if it was already paused.

## Why It Was Built & Comparison with Alternatives
* **NirCmd / SoundVolumeView (NirSoft):** `SoundVolumeView` only manages volume and audio endpoints, while `NirCmd` can emulate the `Play/Pause` media key, which acts as a toggle and resumes playback if media is already paused. Additionally, triggering scripts via Windows Task Scheduler on event logs introduces a ~0.5–1s delay, allowing sound to leak through the speakers.
* **Built-in Player Features (AIMP, PotPlayer, etc.):** Only pause the specific player upon device disconnection and do not work with web browsers (YouTube, VK, Yandex Music, etc.), which lack a native pause-on-disconnect feature.
* **AutoHotkey:** Can intercept device events and compile to an `.exe`, but requires manually writing verbose COM/WinRT wrappers.

`PlayPause.exe` is a single standalone binary (~2 MB) that:
1. Subscribes directly to Windows audio endpoint events (`IMMNotificationClient`) and reacts within milliseconds.
2. Temporarily mutes the speakers while pausing playback and restores their previous mute state afterward (if speakers were already muted, they stay muted).
3. Sends a strict non-toggling pause command (`TryPauseAsync`) directly via Windows SMTC (`combase.dll`) without spawning PowerShell.
4. Ignores newly connected devices and manual output switching in the system tray.

## Project Structure
* `PlayPause.go` — entry point, CLI argument parsing, and help output
* `audio.go` — Windows Core Audio API (`IAudioEndpointVolume`, `IMMDeviceEnumerator`) and media key emulation
* `smtc.go` — native Windows System Media Transport Controls calls (`TryPlayAsync`, `TryPauseAsync`, `TryStopAsync`, `TrySkipNextAsync`, `TrySkipPreviousAsync`) via `combase.dll`
* `watcher.go` — background headphones disconnect monitor (`IMMNotificationClient`), background process management, and Windows Registry autostart (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`)

## Usage
```cmd
PlayPause.exe [commands...]
```
Running without arguments displays the help message (`help`).

### Available Commands
* `pause` — pause playback (strict off-switch, will not resume if already paused)
* `play` — start playback (strict on-switch, will not pause if already playing)
* `playpause` — toggle play / pause (Media Play/Pause key)
* `stop` — stop playback
* `next` — next track / media
* `prev` — previous track / media
* `mute`, `quiet`, `off` — mute system audio
* `sound`, `on` — unmute system audio
* `watch` — start the headphones disconnect monitor in the background (returns the console immediately)
* `watch-fg` — run the monitor in the current console window with live event logs (for debugging)
* `--daemon` — internal flag to run the monitor directly without a console window (used by `watch` and Windows startup)
* `stopwatch`, `unwatch` — stop the background monitor
* `autostart` — add background monitoring to Windows startup (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`)
* `noautostart` — remove from Windows startup
* `help`, `h`, `?` — show help

### Examples
```cmd
PlayPause.exe mute pause
PlayPause.exe sound play
PlayPause.exe watch
PlayPause.exe stopwatch
PlayPause.exe autostart
PlayPause.exe noautostart
```

## Building from Source
```bash
go build -ldflags="-s -w" -o PlayPause.exe .
```
