package net

import "testing"

func TestChannelCapacityMatchesAdmission(t *testing.T) {
	for _, limit := range []int{400, 700, 701} {
		l := newConnectionLimiter(limit, limit)
		for i := 0; i <= 701; i++ {
			n, max := l.capacity()
			if n != min(i, limit) || max != limit || l.acquire("local") != (n < max) {
				t.Fatalf("limit %d, step %d, got %d / %d", limit, i, n, max)
			}
		}
		l.release("local")
		if n, _ := l.capacity(); n != limit-1 || !l.acquire("local") {
			t.Fatal("released slot not available")
		}
	}
}
