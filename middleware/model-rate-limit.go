package middleware

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/common/limiter"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/i18n"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/setting"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

const (
	ModelRequestRateLimitCountMark        = "MRRL"
	ModelRequestRateLimitSuccessCountMark = "MRRLS"
	modelRateLimitTimeFormat              = "2006-01-02T15:04:05.000Z"
)

// The successful-request limit keeps a list of UTC timestamps, newest first
// and at most the limit long: the completion time of each successful request
// and the admission time of each request still running. The fixed-width UTC
// format orders timestamps as strings, so the scripts compare them directly.
//
// redisSuccessReserveScript admits a request when the list holds fewer than
// ARGV[1] entries newer than ARGV[3], the start of the window, and holds the
// slot with the admission time ARGV[2]. Checking and reserving in one script
// keeps concurrent requests from all passing the same last free slot. The
// ARGV[1]-th newest entry decides, as the list can be longer than a lowered
// limit until the next admission trims it.
const redisSuccessReserveScript = `
local maxCount = tonumber(ARGV[1])
if redis.call('LLEN', KEYS[1]) >= maxCount and redis.call('LINDEX', KEYS[1], maxCount - 1) > ARGV[3] then
  redis.call('EXPIRE', KEYS[1], ARGV[4])
  return 0
end
redis.call('LPUSH', KEYS[1], ARGV[2])
redis.call('LTRIM', KEYS[1], 0, maxCount - 1)
redis.call('EXPIRE', KEYS[1], ARGV[4])
return 1
`

// redisSuccessCompleteScript releases the slot held with the admission time
// ARGV[1]. A successful request records its completion time ARGV[3] instead.
const redisSuccessCompleteScript = `
redis.call('LREM', KEYS[1], 1, ARGV[1])
if ARGV[2] == '1' then
  redis.call('LPUSH', KEYS[1], ARGV[3])
  redis.call('LTRIM', KEYS[1], 0, tonumber(ARGV[4]) - 1)
  redis.call('EXPIRE', KEYS[1], ARGV[5])
end
return 1
`

// maxModelRateLimitTTLSeconds bounds the expiry of the successful-request
// list. Redis rejects an EXPIRE beyond its millisecond range, which would fail
// every request under a very long window; about 68 years never expires early.
const maxModelRateLimitTTLSeconds = math.MaxInt32

// redisSuccessReservation holds a slot of the Redis successful-request limit
// until the outcome of the request is known.
type redisSuccessReservation struct {
	key        string
	reservedAt string
	maxCount   int
	ttl        int64
}

// reserveRedisSuccess admits a request under the successful-request limit of
// key. It returns nil when the limit is reached within the window.
func reserveRedisSuccess(ctx context.Context, rdb *redis.Client, key string, maxCount int, duration int64) (*redisSuccessReservation, error) {
	now := time.Now().UTC()
	// Durations beyond time.Duration's range cover all of the past.
	windowStart := time.Time{}
	if duration < int64(math.MaxInt64/time.Second) {
		windowStart = now.Add(-time.Duration(duration) * time.Second)
	}
	reservation := &redisSuccessReservation{
		key:        key,
		reservedAt: now.Format(modelRateLimitTimeFormat),
		maxCount:   maxCount,
		ttl:        min(duration, maxModelRateLimitTTLSeconds),
	}
	admitted, err := rdb.Eval(ctx, redisSuccessReserveScript, []string{key},
		maxCount, reservation.reservedAt, windowStart.UTC().Format(modelRateLimitTimeFormat), reservation.ttl).Int()
	if err != nil {
		return nil, err
	}
	if admitted != 1 {
		return nil, nil
	}
	return reservation, nil
}

// complete releases the reservation; a successful request is recorded at its
// completion time.
func (r *redisSuccessReservation) complete(ctx context.Context, rdb *redis.Client, success bool) error {
	if r == nil {
		return nil
	}
	succeeded := "0"
	if success {
		succeeded = "1"
	}
	return rdb.Eval(ctx, redisSuccessCompleteScript, []string{r.key},
		r.reservedAt, succeeded, time.Now().UTC().Format(modelRateLimitTimeFormat), r.maxCount, r.ttl).Err()
}

// Redis rate-limit handler.
func redisRateLimitHandler(subject string, duration int64, totalMaxCount, successMaxCount int) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := context.Background()
		rdb := common.RDB

		// 1. Reserve a slot of the successful-request limit; successMaxCount 0 skips it.
		var reservation *redisSuccessReservation
		if successMaxCount > 0 {
			successKey := fmt.Sprintf("rateLimit:%s:%s", ModelRequestRateLimitSuccessCountMark, subject)
			var err error
			reservation, err = reserveRedisSuccess(ctx, rdb, successKey, successMaxCount, duration)
			if err != nil {
				fmt.Println(common.LogText("failed to check the successful request limit: %s", err.Error()))
				abortWithOpenAiMessage(c, http.StatusInternalServerError, "rate_limit_check_failed")
				return
			}
			if reservation == nil {
				abortWithOpenAiMessage(c, http.StatusTooManyRequests, i18n.T(c, i18n.MsgRateLimitReached, map[string]any{"Minutes": setting.ModelRequestRateLimitDurationMinutes, "Max": successMaxCount}))
				return
			}
		}
		// The slot is released however the request ends; only a successful
		// request stays recorded.
		succeeded := false
		defer func() {
			if err := reservation.complete(ctx, rdb, succeeded); err != nil {
				fmt.Println(common.LogText("failed to record the successful request limit: %s", err.Error()))
			}
		}()

		// Enforce the total-request limit with a token bucket unless totalMaxCount is zero.
		if totalMaxCount > 0 {
			totalKey := fmt.Sprintf("rateLimit:%s", subject)
			// Initialize the token bucket.
			tb := limiter.New(ctx, rdb)
			allowed, err := tb.Allow(
				ctx,
				totalKey,
				limiter.WithCapacity(rateLimitCapacity(totalMaxCount, duration)),
				limiter.WithRate(int64(totalMaxCount)),
				limiter.WithRequested(duration),
			)

			if err != nil {
				fmt.Println(common.LogText("failed to check the total request limit: %s", err.Error()))
				abortWithOpenAiMessage(c, http.StatusInternalServerError, "rate_limit_check_failed")
				return
			}

			if !allowed {
				abortWithOpenAiMessage(c, http.StatusTooManyRequests, i18n.T(c, i18n.MsgRateLimitTotalReached, map[string]any{"Minutes": setting.ModelRequestRateLimitDurationMinutes, "Max": totalMaxCount}))
				return
			}
		}

		// 2. Process the request.
		c.Next()
		succeeded = modelRequestSucceeded(c)
	}
}

// In-memory rate-limit handler.
func memoryRateLimitHandler(subject string, duration int64, totalMaxCount, successMaxCount int) gin.HandlerFunc {
	inMemoryRateLimiter.Init(time.Duration(setting.ModelRequestRateLimitDurationMinutes) * time.Minute)

	return func(c *gin.Context) {
		totalKey := ModelRequestRateLimitCountMark + subject
		successKey := ModelRequestRateLimitSuccessCountMark + subject

		// 1. Check the total-request limit; totalMaxCount 0 skips it.
		if totalMaxCount > 0 && !inMemoryRateLimiter.Request(totalKey, totalMaxCount, duration) {
			abortWithOpenAiMessage(c, http.StatusTooManyRequests, i18n.T(c, i18n.MsgRateLimitTotalReached, map[string]any{"Minutes": setting.ModelRequestRateLimitDurationMinutes, "Max": totalMaxCount}))
			return
		}

		var reservation *common.RateLimitReservation
		if successMaxCount > 0 {
			reservation = inMemoryRateLimiter.Reserve(successKey, successMaxCount, duration)
			if reservation == nil {
				abortWithOpenAiMessage(c, http.StatusTooManyRequests, i18n.T(c, i18n.MsgRateLimitReached, map[string]any{"Minutes": setting.ModelRequestRateLimitDurationMinutes, "Max": successMaxCount}))
				return
			}
			defer reservation.Complete(false)
		}

		// 3. Process the request.
		c.Next()

		// 4. Record successful requests in the success counter.
		reservation.Complete(modelRequestSucceeded(c))
	}
}

func modelRequestSucceeded(c *gin.Context) bool {
	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
	return c.Writer.Status() < 400 && !status.ResponseFailed()
}

// ModelRequestRateLimit limits the rate of model requests.
func ModelRequestRateLimit() func(c *gin.Context) {
	return func(c *gin.Context) {
		// Check on each request whether rate limiting is enabled.
		if !setting.ModelRequestRateLimitEnabled {
			c.Next()
			return
		}

		// Calculate the rate-limit parameters.
		duration := rateLimitDurationSeconds(setting.ModelRequestRateLimitDurationMinutes)
		totalMaxCount := setting.ModelRequestRateLimitCount
		successMaxCount := setting.ModelRequestRateLimitSuccessCount

		// Read the user's group.
		group := common.GetContextKeyString(c, constant.ContextKeyTokenGroup)
		if group == "" {
			group = common.GetContextKeyString(c, constant.ContextKeyUserGroup)
		}

		// Read the group's rate-limit configuration. Independently limited groups count by user and group;
		// the remaining groups share the user's global counter.
		subject := strconv.Itoa(c.GetInt("id"))
		groupTotalCount, groupSuccessCount, found := setting.GetGroupRateLimit(group)
		if found {
			totalMaxCount = groupTotalCount
			successMaxCount = groupSuccessCount
			subject += ":" + group
		}

		// Select and run the handler for the configured storage type.
		if common.RedisEnabled {
			redisRateLimitHandler(subject, duration, totalMaxCount, successMaxCount)(c)
		} else {
			memoryRateLimitHandler(subject, duration, totalMaxCount, successMaxCount)(c)
		}
	}
}

func rateLimitDurationSeconds(durationMinutes int) int64 {
	if durationMinutes <= 0 {
		return 0
	}
	minutes := int64(durationMinutes)
	if minutes > math.MaxInt64/60 {
		return math.MaxInt64
	}
	return minutes * 60
}

func rateLimitCapacity(count int, durationSeconds int64) int64 {
	if count <= 0 || durationSeconds <= 0 {
		return 0
	}
	c := int64(count)
	if c > math.MaxInt64/durationSeconds {
		return math.MaxInt64
	}
	return c * durationSeconds
}
