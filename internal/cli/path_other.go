//go:build !windows

package cli

import "errors"

func userPath() (string, error) { return "", nil }

func changeUserPath(string, bool) error {
	return errors.New("请在终端配置中把命令所在目录加入 PATH")
}
