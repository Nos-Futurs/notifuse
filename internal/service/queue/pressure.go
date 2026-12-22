package queue

import (
	"strings"
	"sync"
	"time"

	"github.com/Notifuse/notifuse/pkg/emailerror"
)

type pressure struct {
	sync.Mutex
	tenths     int
	floorSince time.Time
}

func (l *IntegrationRateLimiter) factor(id string) float64 {
	v, ok := l.pressure.Load(id)
	if !ok {
		return 1
	}
	p := v.(*pressure)
	p.Lock()
	defer p.Unlock()
	return float64(p.tenths) / 10
}

func (l *IntegrationRateLimiter) accepted(id string) {
	v, ok := l.pressure.Load(id)
	if !ok {
		return
	}
	p := v.(*pressure)
	p.Lock()
	defer p.Unlock()
	p.floorSince = time.Time{}
	if p.tenths < 10 {
		p.tenths++
	}
}

// A transient refusal halves throughput. Count time at the floor only
// across consecutive refusals, so one late success resets the pause timer.
func (l *IntegrationRateLimiter) refused(id string, now time.Time) bool {
	v, _ := l.pressure.LoadOrStore(id, &pressure{tenths: 10})
	p := v.(*pressure)
	p.Lock()
	defer p.Unlock()
	p.tenths = max(1, p.tenths/2)
	if p.tenths > 1 {
		return false
	}
	if p.floorSince.IsZero() {
		p.floorSince = now
	}
	return now.Sub(p.floorSince) >= 30*time.Second
}

func providerLimit(e *emailerror.ClassifiedError) (limited, quota bool) {
	if e == nil || e.Type == emailerror.ErrorTypeRecipient {
		return false, false
	}
	msg := strings.ToLower(e.Error())
	if strings.Contains(msg, "mailbox full") || strings.Contains(msg, "mailbox quota") || strings.Contains(msg, "recipient quota") {
		return false, false
	}
	for _, hint := range []string{"quota", "not enough credits", "not_enough_credits", "daily limit", "monthly limit", "daily sending limit", "limitexceededexception"} {
		if strings.Contains(msg, hint) {
			return true, true
		}
	}
	if e.HTTPStatus == 429 {
		return true, false
	}
	for _, hint := range []string{"throttl", "rate limit", "rate exceeded", "too many requests", "too many messages per", "sending too fast", "too many emails per"} {
		if strings.Contains(msg, hint) {
			return true, false
		}
	}
	return false, false
}
