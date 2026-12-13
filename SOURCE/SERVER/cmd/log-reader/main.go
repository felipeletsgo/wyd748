// Command log-reader is the wyd-log-reader helper: it serves allowlisted
// journal units and backup receipts to the staff panel over a Unix socket
// (DOCS/server/staff-operations.md). It has no network listener.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"strconv"

	"wydgo/internal/logreader"
)

// systemdListener adopts the socket passed by a systemd .socket unit
// (LISTEN_FDS=1, fd 3), so the socket's owner and mode come from systemd.
func systemdListener() (net.Listener, error) {
	return systemdListenerFrom(os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS"), strconv.Itoa(os.Getpid()), func() *os.File {
		return os.NewFile(3, "systemd-socket")
	})
}

func systemdListenerFrom(listenPID, listenFDs, processPID string, openFile func() *os.File) (net.Listener, error) {
	if listenPID != processPID || listenFDs != "1" {
		return nil, nil
	}
	file := openFile()
	if file == nil {
		return nil, errors.New("systemd socket descriptor is unavailable")
	}
	defer file.Close()
	return net.FileListener(file)
}

func main() {
	deps := logReaderDependencies{
		lookupUser:      user.Lookup,
		systemdListener: systemdListener,
		listen:          net.Listen,
		peerUID:         logreader.PeerUID,
		serve: func(server *logreader.Server, listener net.Listener) error {
			return server.Serve(listener)
		},
	}
	if err := run(os.Args[1:], deps); err != nil {
		log.Fatal(err)
	}
}

type logReaderDependencies struct {
	lookupUser      func(string) (*user.User, error)
	systemdListener func() (net.Listener, error)
	listen          func(string, string) (net.Listener, error)
	peerUID         func(net.Conn) (uint32, error)
	serve           func(*logreader.Server, net.Listener) error
}

func run(args []string, deps logReaderDependencies) error {
	flags := flag.NewFlagSet("log-reader", flag.ContinueOnError)
	socketPath := flags.String("socket", "", "listen on this Unix socket when not socket-activated")
	allowUser := flags.String("allow-user", "wyd-game", "only this local user may connect")
	backupStatus := flags.String("backup-status", "/var/lib/wyd-go-backup/status.json", "backup receipt")
	restoreStatus := flags.String("restore-status", "/var/lib/wyd-go-backup/restore.json", "restore test receipt")
	composeTags := flags.Bool("compose-journal", false, "read allowlisted Docker Compose journal tags for game and player logs")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	account, err := deps.lookupUser(*allowUser)
	if err != nil {
		return fmt.Errorf("allowed user: %w", err)
	}
	allowedUID, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return fmt.Errorf("allowed user ID: %w", err)
	}
	listener, err := deps.systemdListener()
	if err == nil && listener == nil {
		if *socketPath == "" {
			err = errors.New("no systemd socket and no -socket path")
		} else {
			listener, err = deps.listen("unix", *socketPath)
		}
	}
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &logreader.Server{
		Journal:       logreader.Journalctl{ComposeTags: *composeTags},
		BackupStatus:  *backupStatus,
		RestoreStatus: *restoreStatus,
		MaxConcurrent: 2,
		Authorize: func(conn net.Conn) error {
			uid, err := deps.peerUID(conn)
			if err != nil {
				return err
			}
			if uint64(uid) != allowedUID {
				return fmt.Errorf("peer uid %d is not allowed", uid)
			}
			return nil
		},
	}
	log.Printf("log reader ready for user %s", *allowUser)
	return deps.serve(server, listener)
}
