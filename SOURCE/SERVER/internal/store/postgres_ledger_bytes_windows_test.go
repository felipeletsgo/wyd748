package store

import (
	"context"
	"net"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5"
)

type measuredLedgerConn struct {
	net.Conn
	sent, received int64
}

func (c *measuredLedgerConn) Write(buf []byte) (int, error) {
	n, err := c.Conn.Write(buf)
	c.sent += int64(n)
	return n, err
}

func (c *measuredLedgerConn) Read(buf []byte) (int, error) {
	n, err := c.Conn.Read(buf)
	c.received += int64(n)
	return n, err
}

// Measure the PostgreSQL worker on the same Windows host as the disposable database.
func BenchmarkLocalLedgerPair(b *testing.B) {
	ctx, pool := openHotpathBenchmarkPool(b, nil)
	cfg := pool.Config().ConnConfig.Copy()
	dial := cfg.DialFunc
	var meter *measuredLedgerConn
	cfg.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		c, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		meter = &measuredLedgerConn{Conn: c}
		return meter, nil
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		b.Fatal(err)
	}
	defer conn.Close(ctx)
	if addr, ok := meter.RemoteAddr().(*net.TCPAddr); !ok || !addr.IP.IsLoopback() {
		b.Skip("local PostgreSQL only")
	}
	worker, err := syscall.OpenProcess(0x1000, false, conn.PgConn().PID())
	if err != nil {
		b.Fatal(err)
	}
	defer syscall.CloseHandle(worker)
	cpu := func() int64 {
		var start, end, kernel, user syscall.Filetime
		if err := syscall.GetProcessTimes(worker, &start, &end, &kernel, &user); err != nil {
			b.Fatal(err)
		}
		return (int64(kernel.HighDateTime)+int64(user.HighDateTime))<<32 + int64(kernel.LowDateTime) + int64(user.LowDateTime)
	}
	a, z := buildLoadedBenchmarkAccount("pair", 1), buildLoadedBenchmarkAccount("pair", 2)
	snapshots := func() []*accountSnapshot {
		x, err := snapshotAccount(a)
		if err != nil {
			b.Fatal(err)
		}
		y, err := snapshotAccount(z)
		if err != nil {
			b.Fatal(err)
		}
		return []*accountSnapshot{x, y}
	}
	original := snapshots()
	a.Chars[0].Inv[0], z.Chars[0].Inv[0] = z.Chars[0].Inv[0], a.Chars[0].Inv[0]
	swapped := snapshots()
	write := func(rows []*accountSnapshot) {
		tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			b.Fatal(err)
		}
		err = writeAccountSnapshots(ctx, tx, rows, false)
		if err != nil {
			_ = tx.Rollback(ctx)
			b.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			b.Fatal(err)
		}
	}
	write(original)
	write(swapped)
	write(original)
	meter.sent, meter.received = 0, 0
	before := cpu()
	b.ReportAllocs()
	b.ResetTimer()
	for j := 0; j < b.N; j++ {
		if j%2 == 0 {
			write(swapped)
		} else {
			write(original)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(cpu()-before)/10/float64(b.N), "worker-us/op")
	b.ReportMetric(float64(meter.sent)/float64(b.N), "sent-B/op")
	b.ReportMetric(float64(meter.received)/float64(b.N), "received-B/op")
}
