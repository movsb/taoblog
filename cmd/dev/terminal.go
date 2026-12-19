package main

import (
	"bufio"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Keep terminal signals enabled so Ctrl+C still exits normally.
func keyboardRestarts(restarts chan<- os.Signal) func() {
	stty := func(args ...string) *exec.Cmd {
		cmd := exec.Command("stty", args...)
		cmd.Stdin = os.Stdin
		return cmd
	}
	previous, err := stty("-g").Output()
	if err != nil {
		// Redirected input has no keyboard shortcuts; SIGUSR1 remains available.
		return func() {}
	}
	if err := stty("-icanon", "-echo", "min", "1", "time", "0").Run(); err != nil {
		log.Printf("[dev] 无法启用 Ctrl+R：%v", err)
		return func() {}
	}
	go func() {
		reader := bufio.NewReader(os.Stdin)
		for {
			key, err := reader.ReadByte()
			if err != nil {
				return
			}
			if key == 0x12 { // Ctrl+R
				select {
				case restarts <- syscall.SIGUSR1:
				default:
				}
			}
		}
	}()
	return func() {
		if err := stty(strings.TrimSpace(string(previous))).Run(); err != nil {
			log.Printf("[dev] 恢复终端设置失败：%v", err)
		}
	}
}
