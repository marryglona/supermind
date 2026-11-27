-- Token bucket rate limiter.
-- KEYS[1]: unique rate limiter key
-- ARGV[1]: tokens requested (usually 1)
-- ARGV[2]: tokens generated per second
-- ARGV[3]: bucket capacity

local key = KEYS[1]
local requested = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local capacity = tonumber(ARGV[3])

-- Use the Redis server's clock.
local now = redis.call('TIME')
local nowInSeconds = tonumber(now[1])

-- Read the bucket state.
local bucket = redis.call('HMGET', key, 'tokens', 'last_time')
local tokens = tonumber(bucket[1])
local last_time = tonumber(bucket[2])

-- Initialize the bucket on the first request or after expiration.
if not tokens or not last_time then
    tokens = capacity
    last_time = nowInSeconds
else
    -- Calculate the number of tokens to add.
    local elapsed = nowInSeconds - last_time
    local add_tokens = elapsed * rate
    tokens = math.min(capacity, tokens + add_tokens)
    last_time = nowInSeconds
end

-- Decide whether to allow the request.
local allowed = false
if tokens >= requested then
    tokens = tokens - requested
    allowed = true
end

-- Update the bucket state and set its expiration.
redis.call('HMSET', key, 'tokens', tokens, 'last_time', last_time)
--redis.call('EXPIRE', key, math.ceil(capacity / rate) + 60) -- Allow extra time before expiration.

return allowed and 1 or 0