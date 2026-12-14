package cli

import (
	"errors"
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

func userPath() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer key.Close()
	path, _, err := readPath(key)
	return path, err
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
