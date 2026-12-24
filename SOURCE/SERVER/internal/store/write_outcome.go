package store

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// rejectedWrite certifies that the adapter did not commit the requested write.
// Keep construction private: callers must not relabel an ambiguous store error.
type rejectedWrite struct{ cause error }

// unknownWrite takes precedence over a rejection in its error chain. For
// example, a rejected callback followed by a failed rollback is not a certified
// rejection of the transaction as a whole.
type unknownWrite struct{ cause error }

func (e *unknownWrite) Error() string { return e.cause.Error() }
func (e *unknownWrite) Unwrap() error { return e.cause }

func indeterminateWrite(err error) error { return &unknownWrite{cause: err} }

func (e *rejectedWrite) Error() string {
	return "store: write rejected before commit: " + e.cause.Error()
}
func (e *rejectedWrite) Unwrap() error { return e.cause }

func rejectWrite(err error) error {
	if err == nil || IsWriteRejected(err) {
		return err
	}
	return &rejectedWrite{cause: err}
}

// unsentWrite marks a write that the coordinator never handed to an adapter.
type unsentWrite struct{ reason string }

func (e *unsentWrite) Error() string { return "write never sent: " + e.reason }

// RejectUnsentWrite certifies that no adapter received the write. It takes a
// reason, not an error, so a caller cannot relabel an ambiguous store result.
func RejectUnsentWrite(reason string) error {
	return &rejectedWrite{cause: &unsentWrite{reason: reason}}
}

// IsUnsentWrite reports a certified rejection of a write that never started.
func IsUnsentWrite(err error) bool {
	var unsent *unsentWrite
	return IsWriteRejected(err) && errors.As(err, &unsent)
}

// IsDatabaseRefusal reports a rejection by PostgreSQL itself, for example a
// full disk or a read-only database. A conflict between writes is not one.
func IsDatabaseRefusal(err error) bool {
	var refused *pgconn.PgError
	return IsWriteRejected(err) && errors.As(err, &refused) && !strings.HasPrefix(refused.Code, "40")
}

// IsWriteRejected distinguishes adapter-certified rejection from an unknown
// commit outcome. It does not authorize replay, rollback or releasing resources;
// the operation owner must separately verify its rejection continuation.
func IsWriteRejected(err error) bool {
	var unknown *unknownWrite
	if errors.As(err, &unknown) {
		return false
	}
	var rejected *rejectedWrite
	return errors.As(err, &rejected)
}
