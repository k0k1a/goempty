local key = KEYS[1]
local request_count = redis.call('GET', key)
if request_count then
    if tonumber(request_count) >= tonumber(ARGV[1]) then
        return 0
    end
    redis.call('INCR', key)
    return 1
end

-- Create the counter with its expiry so a failed command cannot leave a permanent key.
local window_ms, utc_offset_ms = tonumber(ARGV[2]), tonumber(ARGV[3])
local server_time = redis.call('TIME')
local now_ms = server_time[1] * 1000 + math.floor(server_time[2] / 1000)
local ttl_ms = window_ms - (now_ms + utc_offset_ms) % window_ms
redis.call('SET', key, 1, 'PX', ttl_ms)
return 1
