// Command vibe-atlas is the console launcher shipped next to the GUI app.
// Keep parsing, help and networking in the app so both entry points always
// use its version, data directory and rules.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	root := filepath.Dir(filepath.Dir(exe))
	program := filepath.Join(root, "Vibe Atlas")
	switch runtime.GOOS {
	case "windows":
		program += ".exe"
		if _, err := os.Stat(program); os.IsNotExist(err) {
			program = filepath.Join(root, "Vibe Atlas Dev.exe")
		}
	case "darwin":
		program = filepath.Join(filepath.Dir(root), "MacOS", "Vibe Atlas")
	}
	args := append([]string{"cli"}, os.Args[1:]...)
	if len(os.Args) == 2 && os.Args[1] == "mcp" {
		args = []string{"mcp"}
	}
	cmd := exec.Command(program, args...)
	// GUI programs on Windows may not inherit a usable console handle.
	// Use pipes for output even at an interactive prompt. Only accept
	// piped/file input so an omitted pipe never hangs an agent.
	if stat, err := os.Stdin.Stat(); err == nil && stat.Mode()&os.ModeCharDevice == 0 {
		cmd.Stdin = os.Stdin
	}
	cmd.Stdout = struct{ io.Writer }{os.Stdout}
	cmd.Stderr = struct{ io.Writer }{os.Stderr}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "无法启动 Vibe Atlas，请保留解压后的目录结构。", err)
		os.Exit(1)
	}
}
