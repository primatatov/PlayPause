package main

import (
	"fmt"
	"os"
	"strings"
)

func printHelp() {
	fmt.Println("Usage: PlayPause.exe [commands...]")
	fmt.Println("\nAvailable commands (can be chained):")
	fmt.Println("  pause               - pause playback (strict off-switch)")
	fmt.Println("  play                - start playback (strict on-switch)")
	fmt.Println("  playpause           - toggle play/pause")
	fmt.Println("  stop                - stop playback")
	fmt.Println("  next                - next track")
	fmt.Println("  prev                - previous track")
	fmt.Println("  mute, quiet, off    - mute system audio")
	fmt.Println("  sound, on           - unmute system audio")
	fmt.Println("  watch               - start background headphones disconnect monitor")
	fmt.Println("  watch-fg            - run monitor in foreground console with live logs")
	fmt.Println("  --daemon            - internal flag to run monitor without console window")
	fmt.Println("  stopwatch, unwatch  - stop background monitor")
	fmt.Println("  autostart           - add background monitor to Windows startup")
	fmt.Println("  noautostart         - remove from Windows startup")
	fmt.Println("  help, h, ?          - show this help message")
}

func main() {
	args := os.Args[1:]

	if len(args) == 0 {
		printHelp()
		return
	}

	for _, arg := range args {
		cmd := strings.ToLower(strings.TrimLeft(arg, "-/"))
		switch cmd {
		case "help", "h", "?":
			printHelp()
			return
		case "daemon":
			startWatcher(true)
			return
		case "watch-fg":
			startWatcher(false)
			return
		case "watch":
			startBackgroundWatcher()
		case "stopwatch", "unwatch":
			stopBackgroundWatcher(false)
		case "autostart":
			setAutostart(true)
		case "noautostart":
			setAutostart(false)
		case "stop":
			if !smtcCommand(12) {
				sendKey(VK_MEDIA_STOP)
			}
		case "pause":
			smtcCommand(11)
		case "play":
			smtcCommand(10)
		case "playpause":
			sendKey(VK_MEDIA_PLAY_PAUSE)
		case "next":
			if !smtcCommand(16) {
				sendKey(VK_MEDIA_NEXT_TRACK)
			}
		case "prev":
			if !smtcCommand(17) {
				sendKey(VK_MEDIA_PREV_TRACK)
			}
		case "mute", "quiet", "off":
			setMute(true)
		case "sound", "on":
			setMute(false)
		default:
			fmt.Printf("Unknown command: %s\n\n", arg)
			printHelp()
			return
		}
	}
}
