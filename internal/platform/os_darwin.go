package platform

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// allPIDs lists the processes, from sysctl kern.proc.all.
func allPIDs() []int {
	procs, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	out := make([]int, 0, len(procs))
	for _, p := range procs {
		if p.Proc.P_pid > 0 {
			out = append(out, int(p.Proc.P_pid))
		}
	}
	return out
}

// ProcessStart identifies a running process even when its PID can be reused.
func ProcessStart(pid int) (uint64, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if errors.Is(err, unix.ESRCH) || errors.Is(err, unix.ENOENT) {
		return 0, os.ErrNotExist
	}
	if err != nil {
		return 0, err
	}
	if int(k.Proc.P_pid) != pid {
		return 0, os.ErrNotExist
	}
	tv := k.Proc.P_starttime
	return uint64(tv.Sec)*1_000_000 + uint64(tv.Usec), nil
}
