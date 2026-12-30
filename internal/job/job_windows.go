// Package job ties a program to this one: it ends with it, however that one ends.
package job

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Job is a group of programs, which ends once it is closed.
type Job windows.Handle

// New returns an empty one.
func New() (Job, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return Job(job), nil
}

// Add puts a program that runs in the group, with those that it starts from then on.
func (j Job) Add(p *os.Process) error {
	var failed error
	err := p.WithHandle(func(handle uintptr) {
		failed = windows.AssignProcessToJobObject(windows.Handle(j), windows.Handle(handle))
	})
	return errors.Join(err, failed)
}

// Close ends what is left of the group.
func (j Job) Close() { _ = windows.CloseHandle(windows.Handle(j)) }
