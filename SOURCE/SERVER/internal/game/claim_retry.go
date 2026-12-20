package game

import "time"

// Keep each online recipient independent. A new character does not inherit a delay.
type claimRetry struct {
	uid      string
	failures uint8
	after    time.Time
}

func (r *claimRetry) waiting(uid string, now time.Time) bool {
	return r.uid == uid && now.Before(r.after)
}
func (r *claimRetry) postpone(uid string, now time.Time) {
	if r.uid != uid {
		*r = claimRetry{uid: uid}
	}
	if r.failures < 6 {
		r.failures++
	}
	r.after = now.Add(min(time.Second<<(r.failures-1), 30*time.Second))
}
