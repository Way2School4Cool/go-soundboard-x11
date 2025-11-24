package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	// Use X11 keybinding (xgbutil) on X11 sessions. This avoids the
	// cgo-heavy `gohook` dependency and works without root on X11.
	"github.com/BurntSushi/xgbutil"
	"github.com/BurntSushi/xgbutil/keybind"
	"github.com/BurntSushi/xgbutil/xevent"
)

// Global constants for the virtual mixer node names
const (
	loopbackName    = "go-discord-mixer"
	mixerSourceName = "Go Mixer Source" // The node Discord will see (the output of the mixer)
)

// Define the hotkey-to-sound mapping.
// Key: The combination used for the hotkey (e.g., "ctrl+f1", "shift+h")
// Value: The full path to the audio file.
var hotkeyMap = map[string]string{
	// NOTE: Key names must match the gohook library's expected key identifiers.
	// You may need to adjust these based on your OS and keyboard layout.
	"ctrl+1": "/path/to/your/sound_effect_1.mp3", // Example: Fart sound
	"ctrl+2": "/path/to/your/sound_effect_2.wav", // Example: Applause
	"ctrl+3": "/path/to/your/airhorn_blast.ogg",  // Example: Airhorn
	"ctrl+4": "/path/to/another_sound.mp3",
}

// A mutex to prevent concurrent streaming processes from spamming
var streamMutex sync.Mutex

func main() {
	fmt.Println("--- PipeWire Soundboard Daemon Initializing ---")
	fmt.Printf("OS: %s. Hotkey manager requires running as persistent daemon.\n", runtime.GOOS)

	// --- 1. Check for Dependencies ---
	if !checkDependencies("pw-cli", "pw-cat", "ffmpeg") {
		fmt.Println("\nPlease install the required dependencies (pipewire-tools and ffmpeg) and try again.")
		os.Exit(1)
	}

	// --- 2. Load the PipeWire Loopback Module (The Virtual Mixer) ---
	if !setupMixer() {
		os.Exit(1)
	}

	// --- 3. Start Hotkey Listener Loop ---
	registerHotkeys() // This function blocks indefinitely
}

// registerHotkeys configures and starts the global hotkey listener.
func registerHotkeys() {
	fmt.Println("\n========================================================")
	fmt.Println("SYSTEM READY: Registering and listening for hotkeys (X11)...")
	fmt.Println("Press Ctrl+C to stop the daemon.")
	fmt.Println("========================================================")

	// Connect to X server
	xu, err := xgbutil.NewConn()
	if err != nil {
		fmt.Printf("Error connecting to X server: %v\n", err)
		return
	}

	// Initialize keybind state
	keybind.Initialize(xu)

	// Register each hotkey string from hotkeyMap. The keybind package expects
	// strings like "control-1" or "mod4-F1" (hyphen-separated).
	for hotkeyCombination, filePath := range hotkeyMap {
		ks := normalizeHotkeyString(hotkeyCombination)

		// Create a callback that will stream the audio when fired.
		cb := keybind.KeyPressFun(func(xu *xgbutil.XUtil, ev xevent.KeyPressEvent) {
			fmt.Printf("\n[HOTKEY: %s] Pressed. Playing audio...\n", hotkeyCombination)
			go streamAudioOnce(filePath, loopbackName)
		})

		// Connect the callback on the root window and request a grab.
		if err := cb.Connect(xu, xu.RootWin(), ks, true); err != nil {
			fmt.Printf("Failed to bind hotkey '%s' (%s): %v\n", hotkeyCombination, ks, err)
			continue
		}

		fmt.Printf("Registered: %s -> %s\n", hotkeyCombination, filePath)
	}

	// Enter the event loop to receive key events.
	xevent.Main(xu)
}

// normalizeHotkeyString converts common hotkey notations (e.g., "ctrl+1")
// into the format expected by keybind (e.g., "control-1"). It replaces
// pluses with hyphens and maps common modifier aliases.
func normalizeHotkeyString(s string) string {
	s = strings.ReplaceAll(s, "+", "-")
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)

	// Common alias mappings
	s = strings.ReplaceAll(s, "ctrl", "control")
	s = strings.ReplaceAll(s, "alt", "mod1")
	s = strings.ReplaceAll(s, "meta", "mod4")
	s = strings.ReplaceAll(s, "super", "mod4")

	// Ensure modifier-key separator is '-'
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

// setupMixer ensures the PipeWire loopback module is loaded and provides instructions.
func setupMixer() bool {
	if isModuleLoaded(loopbackName) {
		fmt.Println("Virtual mixer module is already running. Proceeding.")
		return true
	}

	fmt.Println("Attempting to load virtual mixer module...")
	cmdLoadModule := exec.Command("pw-cli", "load-module", "libpipewire-module-loopback",
		fmt.Sprintf("node.name=%s", loopbackName),
		fmt.Sprintf("audio.channels=2"),
		fmt.Sprintf("node.description=%s", mixerSourceName),
		"capture.props={media.class=Audio/Source}",
	)

	output, err := cmdLoadModule.CombinedOutput()
	if err != nil {
		fmt.Printf("Error loading module: %v. Output: %s\n", err, output)
		return false
	}
	fmt.Printf("Virtual mixer module loaded successfully.\n")

	// Wait briefly for the nodes to be created
	time.Sleep(1 * time.Second)

	fmt.Printf("\n--- VIRTUAL MIXER SETUP INSTRUCTIONS ---\n")
	fmt.Printf("1. **Discord Input (Source):** '%s' (Select this in Discord settings)\n", mixerSourceName)
	fmt.Printf("2. **Audio Input (Sink):** '%s' (Where mic/sounds are mixed)\n", loopbackName)
	fmt.Println("\nREQUIRED MANUAL STEP: Use **qpwgraph** or **helvum** to connect your actual microphone source")
	fmt.Printf("                      -> to the Sink node named: **%s**\n", loopbackName)
	fmt.Println("--------------------------------------\n")
	return true
}

// streamAudioOnce executes the ffmpeg | pw-cat pipeline for a single playback.
func streamAudioOnce(audioFilePath, targetNodeName string) {
	// Acquire lock to ensure only one sound plays at a time (optional, but prevents overlapping audio issues)
	if !streamMutex.TryLock() {
		fmt.Println("Stream already active. Ignoring keypress.")
		return
	}
	defer streamMutex.Unlock()

	// FFMPEG command: decode audio file into raw 16-bit stereo PCM @ 48kHz, output to stdout.
	cmdFFMPEG := exec.Command("ffmpeg",
		"-i", audioFilePath,
		"-f", "s16le",
		"-acodec", "pcm_s16le",
		"-ac", "2",
		"-ar", "48000",
		"pipe:1",
		"-loglevel", "quiet", // Suppress ffmpeg output
	)

	// PW-CAT command: read raw PCM data from stdin and stream it to the specified node (the sink).
	cmdPWCat := exec.Command("pw-cat",
		"-p",          // Playback mode (sends to a sink)
		"-r", "48000", // Sample rate
		"-t", targetNodeName, // Target node name (the sink part of the loopback)
	)

	// Set up the pipe: ffmpeg stdout -> pw-cat stdin
	pwcatStdin, err := cmdPWCat.StdinPipe()
	if err != nil {
		fmt.Printf("Error creating pw-cat stdin pipe: %v\n", err)
		return
	}
	cmdFFMPEG.Stdout = pwcatStdin

	// Start pw-cat first
	if err := cmdPWCat.Start(); err != nil {
		fmt.Printf("Error starting pw-cat: %v\n", err)
		return
	}
	// Start ffmpeg
	if err := cmdFFMPEG.Start(); err != nil {
		fmt.Printf("Error starting ffmpeg: %v\n", err)
		cmdPWCat.Process.Kill()
		return
	}

	// Wait for FFMPEG to finish and close the pipe
	go func() {
		defer pwcatStdin.Close()
		cmdFFMPEG.Wait()
	}()

	// Wait for pw-cat to finish reading the stream
	cmdPWCat.Wait()
	fmt.Printf("-> Playback finished for: %s\n", audioFilePath)
}

// isModuleLoaded checks if the loopback module with the given name is already running.
func isModuleLoaded(name string) bool {
	cmd := exec.Command("pw-cli", "dump", "Node")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(output), fmt.Sprintf("node.name = \"%s\"", name))
}

// checkDependencies checks for the required tools in the system's PATH.
func checkDependencies(tools ...string) bool {
	allFound := true
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Printf("Dependency not found: %s. Error: %v\n", tool, err)
			allFound = false
		}
	}
	return allFound
}
