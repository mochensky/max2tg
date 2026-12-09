package src

import (
	"sync"
	"time"
)

const (
	telegramGlobalInterval  = time.Second / 30
	telegramGlobalBurst     = 30
	telegramGroupInterval   = 3 * time.Second
	telegramGroupBurst      = 20
	telegramPrivateInterval = time.Second
	telegramPrivateBurst    = 5
)

type rateBucket struct {
	interval time.Duration
	burst    int
	tat      time.Time
}

func (b *rateBucket) cost(cost int) int {
	return min(max(cost, 1), b.burst)
}

func (b *rateBucket) delay(now time.Time, cost int) time.Duration {
	tat := b.tat
	if tat.Before(now) {
		tat = now
	}
	allowAt := tat.Add(time.Duration(b.cost(cost)-b.burst) * b.interval)
	if allowAt.After(now) {
		return allowAt.Sub(now)
	}
	return 0
}

func (b *rateBucket) take(now time.Time, cost int) {
	if b.tat.Before(now) {
		b.tat = now
	}
	b.tat = b.tat.Add(time.Duration(b.cost(cost)) * b.interval)
}

type telegramLimiter struct {
	mu          sync.Mutex
	pausedUntil time.Time
	global      rateBucket
	chats       map[int64]*rateBucket
}

var (
	telegramLimiters   = map[string]*telegramLimiter{}
	telegramLimitersMu sync.Mutex
)

func newTelegramLimiter() *telegramLimiter {
	return &telegramLimiter{
		global: rateBucket{interval: telegramGlobalInterval, burst: telegramGlobalBurst},
		chats:  map[int64]*rateBucket{},
	}
}

func botLimiter(apiURL, token string) *telegramLimiter {
	key := apiURL + "/" + token
	telegramLimitersMu.Lock()
	defer telegramLimitersMu.Unlock()
	limiter, ok := telegramLimiters[key]
	if !ok {
		limiter = newTelegramLimiter()
		telegramLimiters[key] = limiter
	}
	return limiter
}

func (l *telegramLimiter) chat(chatID int64) *rateBucket {
	bucket, ok := l.chats[chatID]
	if !ok {
		bucket = &rateBucket{interval: telegramGroupInterval, burst: telegramGroupBurst}
		if chatID > 0 {
			bucket = &rateBucket{interval: telegramPrivateInterval, burst: telegramPrivateBurst}
		}
		l.chats[chatID] = bucket
	}
	return bucket
}

func (l *telegramLimiter) reserve(chatID int64, cost int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	wait := l.pausedUntil.Sub(now)
	wait = max(wait, l.global.delay(now, cost))
	var chat *rateBucket
	if chatID != 0 {
		chat = l.chat(chatID)
		wait = max(wait, chat.delay(now, cost))
	}
	if wait > 0 {
		return wait
	}

	l.global.take(now, cost)
	if chat != nil {
		chat.take(now, cost)
	}
	return 0
}

func (l *telegramLimiter) wait(chatID int64, cost int) {
	for {
		wait := l.reserve(chatID, cost)
		if wait <= 0 {
			return
		}
		time.Sleep(wait)
	}
}

func (l *telegramLimiter) pause(duration time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if until := time.Now().Add(duration); until.After(l.pausedUntil) {
		l.pausedUntil = until
	}
}
