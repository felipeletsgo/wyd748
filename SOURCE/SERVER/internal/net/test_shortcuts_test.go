package net

import (
	stdnet "net"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

// ListenWithConfig limits sockets before the InitCode. The Session packet
// limit starts only after the handshake and, on its own, does not protect
// against Slowloris or descriptor exhaustion.
func ListenWithConfig(addr string, cfg ListenerConfig, onConn func(*Session)) error {
	ln, err := stdnet.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	ServeListenerWithConfig(ln, cfg, onConn)
	return nil
}
