# go-discord-deck

Lightweight PipeWire-based soundboard daemon with global hotkeys for X11.

Overview
- Plays sound files to a PipeWire loopback node so apps like Discord can use the mixed output as an input source.
- Uses X11 global key grabs (via `xgbutil/keybind`) to listen for hotkeys even when your terminal is not focused.

Requirements
- OS: Linux running an X11 session (not Wayland). Check with:

```bash
echo $XDG_SESSION_TYPE
```

- Go (1.20+ recommended)
- PipeWire tools: `pw-cli`, `pw-cat` (usually provided by `pipewire-tools`/`pipewire-utils`)
- `ffmpeg` (for decoding audio files)

Quick install of Go deps

```bash
cd /home/laika/Documents/go-discord-deck
# Fetch X11 keybind utilities
go get github.com/BurntSushi/xgbutil
```

Build

```bash
cd /home/laika/Documents/go-discord-deck
go build -o go-discord-deck
```

Run

```bash
./go-discord-deck
```

The program will:
- Check that `pw-cli`, `pw-cat`, and `ffmpeg` are available in `PATH`.
- Attempt to load a PipeWire loopback module (node name: `go-discord-mixer`).
- Register global hotkeys defined in `hotkeyMap` in `main.go` and play the mapped audio file when fired.

Config: hotkeyMap

Open `main.go` and edit the `hotkeyMap` variable. Keys use a simple notation like `ctrl+1`, `ctrl+F1`, `alt+shift+h`, etc. The code normalizes them into the format expected by X `keybind`:
- `ctrl` -> `control`
- `alt` -> `mod1`
- `meta`/`super` -> `mod4`

Example:

```go
var hotkeyMap = map[string]string{
  "ctrl+1": "/path/to/sound1.mp3",
  "ctrl+2": "/path/to/sound2.wav",
}
```

Notes about global key capture (your question answered)
- Yes — on X11 the program uses X's GrabKey mechanism (via `xgbutil/keybind`) and will receive key events even when the terminal (or any window) is not focused. This is because the listener grabs the key on the X root window so your app receives the event globally.
- Caveats:
  - If another application or the window manager has already grabbed the same key combination, binding will fail with an AccessError and the program will print a "Failed to bind hotkey" message for that key.
  - Some desktop environments reserve certain global shortcuts (e.g., PrintScreen, Ctrl+Alt+T) which you cannot grab unless you reconfigure the DE.
  - This approach only works on X11. On Wayland global key grabbing is restricted; you must use compositor-specific APIs, register DE shortcuts, or read from the input device (`/dev/input/*`) with appropriate permissions.

PipeWire setup notes
- The program attempts to load `libpipewire-module-loopback` with node.name `go-discord-mixer`. After starting the daemon, open a patching GUI such as `qpwgraph` or `helvum` and connect your physical microphone source to the loopback sink so the mix is audible to applications reading the loopback source.

Troubleshooting
- Missing dependencies: ensure `pw-cli`, `pw-cat`, and `ffmpeg` are installed and on `PATH`.
- Hotkey not working: check program output for binding failures; ensure the combination is not grabbed by another process/WM.
- Not on X11: if `echo $XDG_SESSION_TYPE` prints `wayland`, use an alternative approach (evdev or DE-registered shortcuts). See the earlier discussion in code comments.

Reverting or running an example only
- If you prefer a non-invasive example instead of modifying `main.go`, I can add `examples/x11-hotkeys/` with a standalone example that demonstrates the X11 hotkey wiring and calls a simple test action instead of the audio pipeline.

Security
- The X11 grab approach does not require root. Do not run GUI apps as root routinely.

If you want, I can:
- Add an `examples/` folder with a standalone example,
- Add a small `systemd` unit to run the daemon as a user service,
- Or adjust hotkey parsing/mappings to support more aliases.

