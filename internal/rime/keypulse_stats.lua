local M = {}

local dir_ready = false
local last_ascii = nil
local state_path = nil
local events_path = nil

local function is_cjk(code)
  return (code >= 0x3400 and code <= 0x4DBF) or
    (code >= 0x4E00 and code <= 0x9FFF) or
    (code >= 0xF900 and code <= 0xFAFF) or
    (code >= 0x20000 and code <= 0x2FA1F)
end

local function count(text)
  local zh, words, chars = 0, 0, 0
  local word, has_alpha = false, false
  local function flush()
    if word and has_alpha then words = words + 1 end
    word, has_alpha = false, false
  end
  for _, code in utf8.codes(text) do
    if is_cjk(code) then
      flush(); zh = zh + 1
    elseif (code >= 48 and code <= 57) or (code >= 65 and code <= 90) or
        (code >= 97 and code <= 122) or code == 39 or code == 45 then
      word = true
      if (code >= 65 and code <= 90) or (code >= 97 and code <= 122) then has_alpha = true end
      if code < 128 then chars = chars + 1 end
    else
      flush()
    end
  end
  flush()
  return zh, words, chars
end

local function shell_quote(value)
  return string.format("'%s'", tostring(value):gsub("'", "'\\''"))
end

local function ensure_dir()
  if dir_ready then return end
  local dir = os.getenv("HOME") .. "/Library/Application Support/KeyPulse"
  os.execute("mkdir -p " .. shell_quote(dir))
  state_path = dir .. "/rime-state.json"
  events_path = dir .. "/rime-events.ndjson"
  dir_ready = true
end

local function atomic_write(path, content)
  local tmp = path .. ".tmp"
  local f = io.open(tmp, "w")
  if not f then return end
  f:write(content)
  f:flush()
  f:close()
  os.rename(tmp, path)
end

local function write_state(ascii)
  ensure_dir()
  last_ascii = ascii
  local value = string.format('{"ascii_mode":%s,"ts":%d}\n', ascii and "true" or "false", os.time())
  pcall(atomic_write, state_path, value)
end

function M.func(key, env)
  local ctx = env.engine.context
  if ctx:get_option("ascii_mode") ~= last_ascii then
    write_state(ctx:get_option("ascii_mode"))
  end
  return 2
end

function M.init(env)
  ensure_dir()

  local option_notifier = function(ctx, name)
    if name == "ascii_mode" then
      pcall(write_state, ctx:get_option("ascii_mode"))
    end
  end
  local commit_notifier = function(ctx)
    pcall(function()
      local zh, words, chars = count(ctx:get_commit_text())
      if zh == 0 and words == 0 and chars == 0 then
        return
      end
      ensure_dir()
      local f = io.open(events_path, "a")
      if f then
        f:write(string.format('{"ts":%d,"zh":%d,"en_words":%d,"en_chars":%d}\n', os.time(), zh, words, chars))
        f:flush()
        f:close()
      end
      if zh > 0 then
        local ascii = ctx:get_option("ascii_mode")
        local changed = last_ascii ~= false or ascii ~= false
        last_ascii = false
        if changed then
          write_state(false)
        end
      end
    end)
  end

  env.__keypulse_option_notifier = option_notifier
  env.__keypulse_commit_notifier = commit_notifier
  env.__keypulse_option_conn = env.engine.context.option_update_notifier:connect(option_notifier)
  env.__keypulse_commit_conn = env.engine.context.commit_notifier:connect(commit_notifier)
  pcall(write_state, env.engine.context:get_option("ascii_mode"))
end

function M.fini(env)
  pcall(function()
    if env.__keypulse_option_conn then
      env.__keypulse_option_conn:disconnect()
    end
    if env.__keypulse_commit_conn then
      env.__keypulse_commit_conn:disconnect()
    end
  end)
  env.__keypulse_option_conn = nil
  env.__keypulse_commit_conn = nil
  env.__keypulse_option_notifier = nil
  env.__keypulse_commit_notifier = nil
end

return M
