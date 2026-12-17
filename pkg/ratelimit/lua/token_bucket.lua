local key = KEYS[1]
local units_per_ms = tonumber(ARGV[1])
local units_per_token = tonumber(ARGV[2])
local capacity_units = tonumber(ARGV[3])
local server_time = redis.call('TIME')
local now_ms = server_time[1] * 1000 + math.floor(server_time[2] / 1000)
local state = redis.call('HMGET', key, 'balance', 'updated_at')
-- Integer units preserve partial tokens between requests.
local balance = capacity_units
if state[1] then
    local elapsed_ms = math.max(0, now_ms - tonumber(state[2]))
    balance = math.min(capacity_units, tonumber(state[1]) + elapsed_ms * units_per_ms)
end
if balance < units_per_token then
    return 0
end
balance = balance - units_per_token
redis.call('HSET', key, 'balance', string.format('%.0f', balance), 'updated_at', now_ms)
redis.call('PEXPIRE', key, math.ceil(capacity_units / units_per_ms))
return 1
