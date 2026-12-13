package logreader

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"time"
)

// ErrCursorExpired reports a cursor the journal no longer resolves, usually
// after rotation removed its entry.
var ErrCursorExpired = errors.New("logreader: cursor expired")

// Journalctl reads allowlisted systemd units or Compose tags without a shell.
type Journalctl struct {
	Path        string
	ComposeTags bool
}

type journalProcess interface {
	StdoutPipe() (io.ReadCloser, error)
	Start() error
	Wait() error
}

type journalLine struct {
	Cursor   string          `json:"__CURSOR"`
	Realtime string          `json:"__REALTIME_TIMESTAMP"`
	Priority string          `json:"PRIORITY"`
	Message  json.RawMessage `json:"MESSAGE"`
}

// journalMessage decodes MESSAGE, which journald emits as a string or, for
// non-UTF-8 payloads, as an array of byte values.
func journalMessage(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var bytes []byte
	var values []int
	if json.Unmarshal(raw, &values) == nil {
		for _, v := range values {
			if v >= 0 && v < 256 {
				bytes = append(bytes, byte(v))
			}
		}
	}
	return string(bytes)
}

func journalArgs(unit string, r Request) []string {
	args := []string{"--unit=" + unit, "--output=json", "--no-pager", "--quiet", "--reverse",
		"--priority=0.." + strconv.Itoa(r.Priority)}
	if r.Cursor != "" {
		// journalctl rejects --since with --cursor. Bound resumed pages while scanning.
		return append(args, "--cursor="+r.Cursor)
	}
	args = append(args, "--since=@"+strconv.FormatInt(r.Since.Unix(), 10))
	if !r.Until.IsZero() {
		args = append(args, "--until=@"+strconv.FormatInt(r.Until.Unix(), 10))
	}
	return args
}

func (j Journalctl) Read(ctx context.Context, unit string, r Request, scanLimit int) ([]Entry, bool, error) {
	return j.read(ctx, unit, r, scanLimit, func(ctx context.Context, path string, args ...string) journalProcess {
		return exec.CommandContext(ctx, path, args...)
	})
}

func (j Journalctl) read(ctx context.Context, unit string, r Request, scanLimit int,
	newProcess func(context.Context, string, ...string) journalProcess) ([]Entry, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	path := j.Path
	if path == "" {
		path = "journalctl"
	}
	processCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	args := journalArgs(unit, r)
	if j.ComposeTags {
		switch unit {
		case "wyd-game*.service":
			args = append(args[1:], "CONTAINER_TAG=wyd-compose-game-ch1", "CONTAINER_TAG=wyd-compose-game-ch2")
		case "wyd-player.service":
			args = append(args[1:], "CONTAINER_TAG=wyd-compose-player")
		case "wyd-backup.service":
			// Backups still run as a host service.
		default:
			return nil, false, errors.New("unknown journal source")
		}
	}
	cmd := newProcess(processCtx, path, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	entries := make([]Entry, 0, min(scanLimit, 512))
	since, until := r.Since.Truncate(time.Second).UnixMicro(), r.Until.Truncate(time.Second).UnixMicro()
	cursorFound := r.Cursor == ""
	more, stopped := false, false
	for scanner.Scan() {
		var line journalLine
		if json.Unmarshal(scanner.Bytes(), &line) != nil || line.Cursor == "" {
			continue
		}
		// The inclusive seek can return a nearby entry if the cursor is gone.
		if line.Cursor == r.Cursor {
			cursorFound = true
			continue
		}
		if !cursorFound {
			stopped = true
			break
		}
		micros, timeErr := strconv.ParseInt(line.Realtime, 10, 64)
		if r.Cursor != "" && timeErr == nil {
			if micros < since {
				stopped = true
				break
			}
			if !r.Until.IsZero() && micros > until {
				continue
			}
		}
		if len(entries) == scanLimit {
			more, stopped = true, true
			break
		}
		priority, _ := strconv.Atoi(line.Priority)
		entries = append(entries, Entry{Cursor: line.Cursor, Time: time.UnixMicro(micros).UTC(), Priority: priority,
			Message: journalMessage(line.Message)})
	}
	scanErr := scanner.Err()
	if stopped || scanErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if scanErr != nil {
		return nil, false, scanErr
	}
	// A deliberate stop closes the process after the reader has its result.
	if waitErr != nil && !stopped {
		return nil, false, waitErr
	}
	if !cursorFound {
		return nil, false, ErrCursorExpired
	}
	return entries, more, nil
}
