//go:build !linux

package pulse

import "net"

// write sends a packet. Only the tests speak to a server on other systems.
func write(conn net.Conn, data []byte) error {
	_, err := conn.Write(data)
	return err
}
