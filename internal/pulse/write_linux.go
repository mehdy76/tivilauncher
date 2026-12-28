package pulse

import (
	"io"
	"net"
	"os"
	"syscall"
)

// write sends a packet with who sends it, as libpulse does. Left to the kernel,
// the server only learns it if it asked before the packet left: the first one
// may arrive before that, and a PulseAudio without our cookie then refuses us.
func write(conn net.Conn, data []byte) error {
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		_, err := conn.Write(data)
		return err
	}
	who := syscall.UnixCredentials(&syscall.Ucred{Pid: int32(os.Getpid()), Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid())})
	n, _, err := unix.WriteMsgUnix(data, who, nil)
	if err == nil && n < len(data) {
		var rest int
		rest, err = unix.Write(data[n:])
		if err == nil && n+rest < len(data) {
			err = io.ErrShortWrite
		}
	}
	return err
}
