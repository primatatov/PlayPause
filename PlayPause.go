package main

import (
	"fmt"
	"os"
	"strings"
)

func printHelp() {
	fmt.Println("Использование: PlayPause.exe [команды...]")
	fmt.Println("\nДоступные команды (можно указывать несколько подряд):")
	fmt.Println("  pause               - поставить на паузу (строгий выключатель)")
	fmt.Println("  play                - запустить воспроизведение (строгий включатель)")
	fmt.Println("  playpause           - переключить пауза/воспроизведение")
	fmt.Println("  stop                - остановить воспроизведение")
	fmt.Println("  next                - следующий трек")
	fmt.Println("  prev                - предыдущий трек")
	fmt.Println("  mute, quiet, off    - выключить звук (Mute)")
	fmt.Println("  sound, on           - включить звук (Unmute)")
	fmt.Println("  watch               - запустить мониторинг отключения наушников в фоне")
	fmt.Println("  watch-fg            - запустить мониторинг в текущем окне консоли с логом")
	fmt.Println("  --daemon            - прямой запуск мониторинга без окна консоли (для автозагрузки)")
	fmt.Println("  stopwatch, unwatch  - остановить фоновый мониторинг")
	fmt.Println("  autostart           - добавить фоновый мониторинг в автозагрузку Windows")
	fmt.Println("  noautostart         - убрать из автозагрузки Windows")
	fmt.Println("  help, h, ?          - показать эту справку")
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
			fmt.Printf("Неизвестная команда: %s\n\n", arg)
			printHelp()
			return
		}
	}
}
