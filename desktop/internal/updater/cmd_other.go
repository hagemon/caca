//go:build !windows

package updater

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
