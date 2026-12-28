package sound

// runs reports whether a process, or one that it descends from, runs exe. The
// numbers of the dead are given to new processes, so a parent younger than its
// child is not its parent.
func runs(pid uint32, exe string, look func(pid uint32) (process, error)) bool {
	var child process
	for depth := 0; pid != 0 && depth < 16; depth++ {
		p, err := look(pid)
		if err != nil || (depth > 0 && p.started > child.started) {
			return false
		}
		if p.is(exe) {
			return true
		}
		pid, child = p.parent, p
	}
	return false
}

// silence is under what a program that plays nothing may leave.
const silence = 0.0005
