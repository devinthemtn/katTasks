-- set an alert in 5, 15, 30 min… or start a pomodoro
-- Built into katTasks. It sets an alert: tag, a one-time alert with the
-- short alert sound; use kat.alarm_in for a ringing alarm: instead. To
-- change the presets, copy this file to alert.lua in your scripts folder
-- and edit it: yours is used instead.
local presets = {
  { "5 min", "5m", "Timer 5 min" },
  { "15 min", "15m", "Timer 15 min" },
  { "30 min", "30m", "Timer 30 min" },
  { "1 hour", "1h", "Timer 1 hour" },
  { "Pomodoro (25 min focus)", "25m", "Pomodoro done" },
  { "Short break (5 min)", "5m", "Break over" },
  { "Long break (15 min)", "15m", "Long break over" },
  { "Focus block (50 min)", "50m", "Focus block done" },
  { "Break after focus (10 min)", "10m", "Break over" },
}

local labels = {}
for i, p in ipairs(presets) do labels[i] = p[1] end

local pick = kat.choose("Set alert (now " .. kat.now .. ")", labels, { typed = "minutes" })
if not pick then return nil end -- cancelled: just drop /alert

-- Typed digits: that many minutes.
local mins = tonumber(pick)
if mins then
  if mins < 1 then return nil end
  if kat.input == "" then kat.replace("Timer " .. mins .. " min") end
  return kat.alert_in(mins)
end

for _, p in ipairs(presets) do
  if p[1] == pick then
    if kat.input == "" then kat.replace(p[3]) end
    return kat.alert_in(p[2])
  end
end
