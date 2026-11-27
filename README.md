# Weatherdesk

Weatherdesk brings your local weather to the Windows desktop. Choose a city and watch snow, rain, fog, thunderstorms, and autumn leaves change with current conditions. The overlay lets your clicks pass through, so you can keep using your apps while the weather runs.

## What's new in v1.3

Move your mouse to steer snowflakes, raindrops, hail, leaves, and wind gusts on the screen with your pointer. Move left, right, up, or down and the particles follow. When you stop, they gradually return to their normal drift.

**Weather follows cursor** is enabled by default and works in both live weather and preview modes. You can switch it off in Settings.

## Features

- **Live weather and offline previews.** Pick a city for automatic weather, or try any effect without choosing a city or connecting to the internet.
- **Interactive snow and leaves.** Snow and autumn leaves can pile up on window edges, the taskbar, and desktop icons when Windows makes their positions available. Sweep piles with the pointer or use **Send plow** to clear the taskbar.
- **Build a snowman.** Scoop snow into snowballs and stack three together. A finished snowman slowly melts.
- **Thunderstorms.** Heavy slanted rain, gusts, a darker desktop, and branching lightning. You can turn the bolts and flashes off with **Lightning effects**.
- **System tray controls.** Close Settings to keep the effects running. Use the tray icon near the clock to reopen Settings, pause, refresh the weather, send the plow, or exit.

## Quick start

Weatherdesk runs on Windows 10 and 11. The portable build requires no installer or administrator rights.

1. Download and extract the Weatherdesk v1.3 ZIP.
2. Run `Weatherdesk.exe` on an Intel or AMD PC. Use `Weatherdesk-ARM64.exe` if Windows lists an ARM-based processor in **Settings → System → About**.
3. Search for your city, select the correct result, and click **Use this city**. Leave the effects dropdown on **Live weather (automatic)**.
4. To try cursor following right away, choose **Preview: Heavy snow**, **Preview: Autumn leaves**, or **Preview: Thunderstorm**, then sweep your mouse across the screen.

## Snow and leaf controls

| Shortcut | Action |
| --- | --- |
| `Ctrl+Alt+S` | Scoop a snowball from a nearby flake or pile. Press again to place it. Place three snowballs together to build a snowman. |
| Hold `Ctrl+Alt+D` and move the mouse | Sweep snow or leaves aside. Move faster to scatter them. |
| `Ctrl+Alt+X` | Cancel the snowball you're holding or knock apart the section of a snowman you're pointing at. |

## Build from source

Use Go 1.24 or newer. Weatherdesk uses the Go standard library.

Open PowerShell in the folder that contains `go.mod`. In the release ZIP, that folder is `Source`.

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -ldflags="-H=windowsgui -s -w" -o Weatherdesk.exe .
```

For an ARM64 build, set `$env:GOARCH = 'arm64'` and use `-o Weatherdesk-ARM64.exe`.

From a fresh terminal using your host's default Go settings, run the automated tests:

```text
go test -buildvcs=false ./...
```

The automated animation tests passed, and both Windows builds compiled. Cursor input on a physical Windows desktop still needs a hands-on check.

## Weather data and settings

Weatherdesk uses [Open-Meteo](https://open-meteo.com/) for city search and current weather. It sends your search text during city lookup and your selected city's coordinates when refreshing the weather. It checks for updates every five minutes while running, after the PC wakes, or when you select **Refresh weather**. The weather visuals are based on model estimates for the selected location.

Your selected city and effect preferences are saved locally in `%APPDATA%\Weatherdesk\preferences.json`.
