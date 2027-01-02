<!-- header:start -->
<p align="center"><img src=".github/assets/banner-en.png" alt="BlackoutMode: Your laptop lasts until the power is back" width="100%"></p>

<p align="center">
<a href="https://github.com/vkardin/blackoutmode/releases/latest"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-download-en.svg" height="46" alt="Download"></a>
<a href="https://vkardin.github.io/blackoutmode/"><img src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/button-blackoutmode-site-en.svg" height="46" alt="Website"></a>
</p>

<p align="center">Windows 10 and 11 · free · MIT<br>
<b>English</b> · <a href="README.ru.md">Русский</a> · <a href="README.uk.md">Українська</a></p>
<!-- header:end -->

A small Windows tray app I wrote to keep my laptop alive through power outages. When the charger goes dead it squeezes the power draw, and when the grid is back it puts everything the way it was. Over time it grew profiles for games, films and builds, a power bank counter, a weekly clean-up and a window to see what is going on. Free, no account, nothing leaves your laptop.

<p align="center"><img src="docs/overview.png" width="760" alt="BlackoutMode window: draw, time left, battery and power bank, today's outage schedule"></p>

## Install

1. Download `BlackoutMode-x.y.z.exe` from [Releases](../../releases/latest) and run it. With the box "Run with administrator rights" Windows asks once, and after that the program starts without questions.
2. A lightning icon appears in the tray, and on the first run the window asks what power bank you have and where you live, for the outage schedule.
3. A click on the icon, left or right, opens the quick panel at once: charge, schedule, mode, profile, power bank, update and settings. Shift + right click gives the classic menu.

No installation: `BlackoutMode-x.y.z-portable.zip`, everything stays in one folder.

Windows 10 or 11. Administrator rights are optional: without them pausing services, the cooling profile and part of the clean-up are skipped. New versions are picked up by the program itself: it tells you, you press **Update**.

## What it does

- **No-power mode.** Turns on by itself when the charger is gone: turbo boost off, efficient cores first, lower screen refresh rate and brightness, Bluetooth off, background services and VPN clients paused. Programs that load the processor in the background are held back, browsers and Telegram are left alone. On my laptop this takes the draw from 30–60 W down to 12–17 W
- **How long it lasts.** The draw is measured on battery and remembered separately for work, films and games, so the time left is honest on a power bank too, where it cannot be measured
- **Power bank.** Counts how much is left in it. Click its percent and type what the bank shows: the estimate is corrected, and the program learns how much the bank really gives
- **USB hub.** Notices a connected hub, shows what it draws and how much longer the charge lasts without it. It can be measured on your laptop, and the power bank estimate takes it into account
- **Outage schedule.** For Ukraine it reads the open data of [Koly Ye](https://vkardin.github.io/koly/): warns before an outage, tops the battery up beforehand and switches back when power returns: step by step, after a pause, so the video card drivers have time to wake up
- **Will it last until power is back.** Compares what the battery and the power bank have left with when the schedule brings the power back. If it falls short, it warns early and dims the screen
- **Last until.** Pick a time, or “until power is back”, and the program keeps the draw low enough: dims the screen, limits the processor, holds browsers back in the background. Once there is some to spare it eases off. If even that will not do, it says so early
- **Before an outage.** One message: when the power goes and comes back, what is left in the laptop, the power bank and the headphones, whether it will last and what to charge
- **Almost empty.** If you like, the laptop switches off properly at 3% instead of just dying. You get a minute to say no
- **Headphones.** Without power Bluetooth goes off, but not while headphones are connected. Their charge shows in the panel
- **Profiles.** Game (full power on the charger), game without power (built-in graphics so the video card sleeps), film, quiet, and build and call for special cases. A program opens and its profile turns on. Can be picked by hand too. In games the touchpad goes quiet while a mouse is connected
- **Figures over the game.** A small translucent line in the corner: FPS, load and watts of the processor and the video card, and an estimate for the whole laptop next to what your charger can give. It stays away when Steam shows its own monitor, and nothing is put inside the game. FPS needs administrator rights, video card figures an NVIDIA card
- **Messages to the phone.** Through your own Telegram bot: power lost and back, outage soon, power bank running low, may not last until power is back
- **What the saving gives.** One button compares three minutes without saving and three with it and shows the difference in watts on your laptop
- **On-screen widget.** Charge, time left, battery and power bank bars, when the power goes off or comes back with a countdown, and the next 12 hours of the schedule as a strip. The text stays sharp even on a fully see-through background. Size and lines are adjustable
- **Clean-up.** Temporary files, browser and Windows update caches, old items in the recycle bin. Once a week, only on the charger and when the laptop is idle
- **Health.** Battery wear, temperature, disks, and a warning when something new adds itself to autostart
- **Statistics.** A chart of the last run on battery, draw per mode and the history of outages: what the laptop spent and which programs kept the processor busy
- Light and dark theme, English, Русский, Українська

| Small panel by the tray | Profiles | Clean-up |
|---|---|---|
| ![Small panel](docs/panel.png) | ![Profiles](docs/profiles.png) | ![Clean-up](docs/cleanup.png) |

## What works where

On first start the program checks what the laptop has and hides what is missing.

| Feature | Needs |
|---|---|
| No-power mode, profiles, schedule, power bank, clean-up, statistics | any laptop |
| Cooling profile, battery charge limit, telling the charger from a power bank | Lenovo IdeaPad or Legion |
| Putting the discrete card to sleep | built-in graphics plus NVIDIA |
| Lower refresh rate | a screen that offers one |

I use it every day on my Lenovo. Other laptops: not verified yet. Please [report](../../issues/new/choose) what you find.

## Build

Go 1.24 and the LLVM tools for the resources. The three libraries it needs are in `third_party`, nothing is downloaded:

```
sh tools/build.sh
```

The window is drawn by the WebView2 component that ships with Windows 11 (and with up-to-date Windows 10). Where it is missing, a plain browser window is used instead. Nothing of the window stays in memory after you close it.

## Repository

| Folder | What is inside |
|---|---|
| `*.go` | The program. Files ending in `_windows.go` talk to Windows, the rest is plain logic covered by `core_test.go` |
| [`ui/`](ui) | The window: one HTML file and the fonts |
| [`res/`](res) | Icon, manifest and version resource |
| [`third_party/`](third_party) | go-webview2, go-winloader and the Windows part of golang.org/x/sys, each under its own licence |
| [`tools/`](tools) | `build.sh` runs the tests and builds `dist/BlackoutMode-<version>.exe` and the portable zip |
| [`.github/workflows/`](.github/workflows) | `test.yml` runs the tests and the Windows build; `release.yml` publishes a release when a new version from `main_windows.go` reaches `main` |

## Privacy

BlackoutMode collects no data. Settings and logs live in `%AppData%\BlackoutMode`, the tables with draw and outages in Documents; the portable copy keeps everything in the `data` folder next to it. The only things it downloads are the outage schedule and, once a day, the number of the latest version. Telegram messages go out only if you set up your own bot.

## Feedback and support

- Bugs and ideas: [GitHub Issues](https://github.com/vkardin/blackoutmode/issues)
- A button in Settings makes a problem report: logs, settings and the laptop model in one archive, without any Telegram data.
- The program is free. If it helps you, you can support it on [Ko-fi](https://ko-fi.com/vkardin), [Donatello](https://donatello.to/vkardin) or [with crypto](https://vkardin.github.io/blackoutmode/#donate). A star here helps too.

## License

[MIT](LICENSE) © vkardin. Fonts: Geologica and Onest, SIL Open Font License (see `ui/f`).

<!-- project-family:start -->
## More programs

<p><a href="https://vkardin.github.io/video-glow/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-glow-en.svg" alt="Video Glow: Soft light around the video, in the colours of the picture"></a><a href="https://vkardin.github.io/leveler/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-leveler-en.svg" alt="Leveler: You hear the dialogue, explosions don’t blast"></a><a href="https://vkardin.github.io/snapt/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-snapt-en.svg" alt="Snapt: A screenshot in one key, arrows right on top"></a><a href="https://vkardin.github.io/video-drift/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-video-drift-en.svg" alt="Video Drift: Video in a small window above everything else"></a><a href="https://vkardin.github.io/koly/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-koly-en.svg" alt="Коли Є: When the power goes off, and when it is back"></a><a href="https://vkardin.github.io/porih/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-porih-en.svg" alt="Поріг: A courier’s route right to the door, with the intercom code"></a><a href="https://vkardin.github.io/tukk/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-tukk-en.svg" alt="Tukk: Shake the phone, the flashlight is on"></a><a href="https://vkardin.github.io/klokko/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-klokko-en.svg" alt="Klokko: A calm clock while your phone charges"></a><a href="https://vkardin.github.io/uni-homebot/"><img align="top" width="33.33%" src="https://raw.githubusercontent.com/vkardin/vkardin/main/assets/readme/tile-uni-homebot-en.svg" alt="UNI: Your home server answers in Telegram"></a></p>

<p align="center"><a href="https://vkardin.github.io/">All programs</a> · <a href="https://github.com/vkardin">github.com/vkardin</a></p>
<!-- project-family:end -->
