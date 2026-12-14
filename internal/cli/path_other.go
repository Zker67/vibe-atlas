//go:build !windows

package cli

import (
	"errors"
	"os/exec"
)

func inspectPath(program string) (bool, string, error) {
	found, err := exec.LookPath("vibe-atlas")
	if err != nil {
		return false, "", nil
	}
	if sameDir(found, program) {
		return true, "", nil
	}
	return false, found, nil
}

func changeUserPath(string, bool) error {
	return errors.New("请在终端配置中把命令所在目录加入 PATH")
}
