package cli

import (
	"errors"
	"os/exec"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func readPath(key registry.Key) (string, uint32, error) {
	path, kind, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", registry.EXPAND_SZ, nil
	}
	return path, kind, err
}

func configuredPath(root registry.Key, subkey string) (raw, expanded string, err error) {
	key, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
	if err != nil {
		return "", "", err
	}
	defer key.Close()
	raw, kind, err := readPath(key)
	if err != nil || kind != registry.EXPAND_SZ {
		return raw, raw, err
	}
	expanded, err = registry.ExpandString(raw)
	return raw, expanded, err
}

// Explorer's new children use the current machine PATH followed by the user
// PATH. The running app still has the environment it inherited at launch.
func inspectPath(program string) (bool, string, error) {
	raw, user, err := configuredPath(registry.CURRENT_USER, "Environment")
	if err != nil {
		return false, "", err
	}
	// Only offer to remove an exact user entry that editPath can remove.
	onPath := hasDir(raw, filepath.Dir(program))
	_, machine, err := configuredPath(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	if err != nil {
		return onPath, "", err
	}
	return onPath, pathConflict(program, machine, user), nil
}

func pathConflict(program string, paths ...string) string {
	for _, path := range paths {
		for _, dir := range filepath.SplitList(path) {
			if !filepath.IsAbs(dir) {
				continue
			}
			// Look up extensions on an absolute path without changing PATH
			// for the app or any concurrently starting child process.
			if found, err := exec.LookPath(filepath.Join(dir, "vibe-atlas")); err == nil {
				if sameDir(found, program) {
					return ""
				}
				return found
			}
		}
	}
	return ""
}

func changeUserPath(dir string, install bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	old, kind, err := readPath(key)
	if err != nil {
		return err
	}
	path, err := editPath(old, dir, install)
	if err != nil || path == old {
		return err
	}
	switch {
	case path == "":
		err = key.DeleteValue("Path")
	case kind == registry.EXPAND_SZ:
		err = key.SetExpandStringValue("Path", path)
	case kind == registry.SZ:
		err = key.SetStringValue("Path", path)
	default:
		return errors.New("用户 PATH 的格式不支持自动修改")
	}
	if err != nil {
		return err
	}
	// Notify Explorer so newly launched terminals inherit the update.
	// Existing processes still need restarting.
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
	)
	environment, _ := windows.UTF16PtrFromString("Environment")
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	_, _, _ = send.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(environment)), smtoAbortIfHung, 500, 0)
	return nil
}
