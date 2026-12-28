package voice

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// launch starts a process that Windows ends with this program, and gives how to
// wait for it.
func launch(cmd *exec.Cmd) (wait func(), err error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	job, err := lastingAsLongAs(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	return func() {
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
	}, nil
}

// lastingAsLongAs puts a process in a job that Windows ends with this program.
func lastingAsLongAs(pid int) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		var process windows.Handle
		if process, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid)); err == nil {
			err = windows.AssignProcessToJobObject(job, process)
			_ = windows.CloseHandle(process)
		}
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}
