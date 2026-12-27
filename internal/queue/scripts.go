package queue

import "github.com/redis/go-redis/v9"

// Semua timestamp (ms) dikirim dari Go agar deterministik di Dragonfly.
var (
	joinScript = redis.NewScript(`
local active, waiting, seqKey = KEYS[1], KEYS[2], KEYS[3]
local userKey, sessionKey = KEYS[4], KEYS[5]
local qDataKey, aDataKey = KEYS[6], KEYS[7]
local sid, qtok, atok, uid = ARGV[1], ARGV[2], ARGV[3], ARGV[4]
local now, lease, maxActive = tonumber(ARGV[5]), tonumber(ARGV[6]), tonumber(ARGV[7])

local validActive = redis.call('ZCOUNT', active, '(' .. tostring(now), '+inf')
if validActive < maxActive then
  local exp = now + lease
  redis.call('ZADD', active, exp, sid)
  redis.call('HSET', sessionKey,
    'session_id', sid, 'user_id', uid, 'status', 'allowed',
    'queue_token', '', 'access_token', atok, 'created_at', now,
    'expires_at', exp, 'sequence', '')
  redis.call('HSET', aDataKey, 'kind', 'access', 'status', 'allowed',
    'session_id', sid, 'user_id', uid, 'created_at', now,
    'expires_at', exp, 'sequence', '')
  redis.call('SET', userKey, sid)
  return {'allowed', atok, 0, exp, redis.call('ZCARD', waiting)}
end

local seq = redis.call('INCR', seqKey)
redis.call('ZADD', waiting, seq, sid)
redis.call('HSET', sessionKey,
  'session_id', sid, 'user_id', uid, 'status', 'waiting',
  'queue_token', qtok, 'access_token', '', 'created_at', now,
  'expires_at', '', 'sequence', seq)
redis.call('HSET', qDataKey, 'kind', 'queue', 'status', 'waiting',
  'session_id', sid, 'user_id', uid, 'created_at', now,
  'expires_at', '', 'sequence', seq)
redis.call('SET', userKey, sid)
local rank = redis.call('ZRANK', waiting, sid)
return {'waiting', qtok, rank and (rank + 1) or 0, 0, redis.call('ZCARD', waiting)}
`)

	statusScript = redis.NewScript(`
local raw = redis.call('HGETALL', KEYS[1])
if #raw == 0 then return {0,'invalid','','',0,0,0} end
local d = {}
for i=1,#raw,2 do d[raw[i]] = raw[i+1] end
if tostring(d.user_id) ~= tostring(ARGV[1]) then return {0,'forbidden','','',0,0,0} end
local sid = tostring(d.session_id)
local sraw = redis.call('HGETALL', 'vq:session:' .. sid)
if #sraw == 0 then return {0,'invalid','','',0,0,0} end
local s = {}
for i=1,#sraw,2 do s[sraw[i]] = sraw[i+1] end
local now = tonumber(ARGV[2])
if s.status == 'allowed' then
  local score = redis.call('ZSCORE', KEYS[2], sid)
  if not score or tonumber(score) <= now then return {0,'expired','','',0,0,0} end
  return {1,'allowed',sid,tostring(s.access_token),0,math.ceil((tonumber(score)-now)/1000),0}
end
if s.status == 'waiting' then
  local rank = redis.call('ZRANK', KEYS[3], sid)
  if not rank then return {0,'invalid','','',0,0,0} end
  local pos = rank + 1
  return {1,'waiting',sid,tostring(s.queue_token),pos,0,pos * tonumber(ARGV[3])}
end
return {0,'invalid','','',0,0,0}
`)

	heartbeatScript = redis.NewScript(`
local raw = redis.call('HGETALL', KEYS[1])
if #raw == 0 then return {0,'invalid',0} end
local d = {}
for i=1,#raw,2 do d[raw[i]] = raw[i+1] end
if d.kind ~= 'access' or tostring(d.session_id) ~= tostring(ARGV[1]) or tostring(d.user_id) ~= tostring(ARGV[2]) then
  return {0,'mismatch',0}
end
local now, lease = tonumber(ARGV[3]), tonumber(ARGV[4])
local score = redis.call('ZSCORE', KEYS[2], ARGV[1])
if not score or tonumber(score) <= now then return {0,'expired',0} end
local exp = now + lease
redis.call('ZADD', KEYS[2], exp, ARGV[1])
redis.call('HSET', KEYS[3], 'expires_at', exp)
redis.call('HSET', KEYS[1], 'expires_at', exp)
return {1,'ok',math.floor(lease/1000)}
`)

	releaseScript = redis.NewScript(`
local sraw = redis.call('HGETALL', KEYS[4])
if #sraw == 0 then return {0,'missing',''} end
local s = {}
for i=1,#sraw,2 do s[sraw[i]] = sraw[i+1] end
local sid, uid, token, now, mode = ARGV[1], ARGV[2], ARGV[3], tonumber(ARGV[4]), ARGV[5]

if mode == 'leave' then
  if token ~= s.queue_token and token ~= s.access_token then return {0,'token',''} end
elseif mode == 'lease' then
  if s.status ~= 'allowed' then return {0,'status',''} end
  local score = redis.call('ZSCORE', KEYS[1], sid)
  if not score or tonumber(score) > now then return {0,'active',''} end
elseif mode == 'cart' then
  if s.status ~= 'allowed' then return {0,'status',''} end
  local score = redis.call('ZSCORE', KEYS[3], sid)
  if not score or tonumber(score) > now then return {0,'active',''} end
end

if s.queue_token and s.queue_token ~= '' then redis.call('DEL', 'vq:data:' .. s.queue_token) end
if s.access_token and s.access_token ~= '' then redis.call('DEL', 'vq:data:' .. s.access_token) end
if redis.call('GET', KEYS[5]) == sid then redis.call('DEL', KEYS[5]) end
redis.call('ZREM', KEYS[1], sid)
redis.call('ZREM', KEYS[2], sid)
redis.call('ZREM', KEYS[3], sid)
redis.call('DEL', KEYS[4], KEYS[6], KEYS[7])
return {1, s.status, tostring(s.user_id)}
`)

	promoteScript = redis.NewScript(`
local now, lease = tonumber(ARGV[1]), tonumber(ARGV[2])
local maxActive, newAtok = tonumber(ARGV[3]), ARGV[4]
local validActive = redis.call('ZCOUNT', KEYS[1], '(' .. tostring(now), '+inf')
if validActive >= maxActive then return {0} end
for i=1,50 do
  local item = redis.call('ZPOPMIN', KEYS[2], 1)
  if #item == 0 then return {0} end
  local sid = tostring(item[1])
  local sraw = redis.call('HGETALL', 'vq:session:' .. sid)
  if #sraw > 0 then
    local s = {}
    for j=1,#sraw,2 do s[sraw[j]] = sraw[j+1] end
    if s.status == 'waiting' then
      local exp = now + lease
      redis.call('ZADD', KEYS[1], exp, sid)
      redis.call('HSET', 'vq:session:' .. sid, 'status', 'allowed',
        'access_token', newAtok, 'expires_at', exp)
      redis.call('HSET', 'vq:data:' .. newAtok, 'kind', 'access', 'status', 'allowed',
        'session_id', sid, 'user_id', tostring(s.user_id), 'created_at', now,
        'expires_at', exp)
      if s.queue_token and s.queue_token ~= '' then
        redis.call('HSET', 'vq:data:' .. s.queue_token, 'status', 'promoted')
      end
      redis.call('SET', 'vq:user:' .. tostring(s.user_id), sid)
      return {1, sid, tostring(s.user_id), newAtok}
    end
  end
end
return {0}
`)

	cartCommitScript = redis.NewScript(`
local raw = redis.call('HGETALL', KEYS[1])
if #raw == 0 then return {0,'invalid'} end
local d = {}
for i=1,#raw,2 do d[raw[i]] = raw[i+1] end
if d.kind ~= 'access' or tostring(d.session_id) ~= tostring(ARGV[1]) or tostring(d.user_id) ~= tostring(ARGV[2]) then
  return {0,'mismatch'}
end
local now, exp = tonumber(ARGV[6]), tonumber(ARGV[7])
local score = redis.call('ZSCORE', KEYS[2], ARGV[1])
if not score or tonumber(score) <= now then return {0,'expired'} end
if redis.call('HGET', KEYS[3], 'status') ~= 'allowed' then return {0,'status'} end
local curExp = redis.call('ZSCORE', KEYS[6], ARGV[1])
if curExp and tonumber(curExp) <= now then return {0,'cart_expired'} end
redis.call('HSET', KEYS[4], 'session_id', ARGV[1], 'user_id', ARGV[2],
  'status', 'open', 'expires_at', exp, 'updated_at', now)
redis.call('ZADD', KEYS[6], exp, ARGV[1])
local qty = redis.call('HINCRBY', KEYS[5], ARGV[4], ARGV[5])
return {1, exp, qty}
`)
)
