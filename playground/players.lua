-- Players that do not exist, so that there is something to see. Only for the playground.
-- It reads lines such as "join Maxine etk800 vivace" and "leave Maxine" from FILE.

local M = {}
M.COBALT_VERSION = "1.7.6"

local FILE = "playground-players.txt"
local FIRST = { "Maxine etk800 vivace", "Apex_Anton sunburst", "DriftDora" }
local names, position, ticks = {}, 0, 0

-- The functions of the server get the invented players in addition to the real ones
local function extend(name, answer)
	local real = MP[name]
	MP[name] = function(id, ...)
		if names[id] then return answer(id, ...) end
		return real(id, ...)
	end
end

local function leave(id)
	onPlayerDisconnect(id)
	names[id] = nil
end

local function invent()
	extend("GetPlayerName", function(id) return names[id] end)
	extend("IsPlayerConnected", function() return true end)
	extend("IsPlayerGuest", function() return false end)
	extend("GetPlayerIdentifiers", function(id) return { beammp = tostring(1000 + id), ip = "192.0.2.1" } end)
	extend("GetPlayerVehicles", function() return nil end)
	extend("GetPositionRaw", function() return nil end)
	extend("TriggerClientEvent", function() return true end)
	extend("TriggerClientEventJson", function() return true end)
	extend("SendChatMessage", function(id, text) print("to " .. names[id] .. ": " .. tostring(text)) return true end)
	extend("DropPlayer", function(id, reason) print(names[id] .. " was dropped: " .. tostring(reason)) leave(id) end)
	extend("RemoveVehicle", function(id, car) if players[id] then players[id].vehicles[car] = nil end end)
	local real = MP.GetPlayers
	MP.GetPlayers = function()
		local all = real() or {}
		for id, name in pairs(names) do all[id] = name end
		return all
	end
	MP.GetPlayerCount = function()
		local n = 0
		for _ in pairs(MP.GetPlayers()) do n = n + 1 end
		return n
	end
end

local function idOf(name)
	for id, known in pairs(names) do if known == name then return id end end
end

local function join(words)
	local name = words[1]
	if not name or idOf(name) then return end
	local id = 0
	while names[id] or players[id] do id = id + 1 end
	-- the same way a real player takes, including whitelist and bans
	local refused = onPlayerAuth(name, "USER", false, { beammp = tostring(1000 + id), ip = "192.0.2.1" })
	if refused then
		print(name .. " may not join: " .. tostring(refused))
		return
	end
	names[id] = name
	onPlayerConnecting(id)
	onPlayerJoining(id)
	onPlayerJoin(id)
	for i = 2, #words do
		if players[id] then players[id].vehicles[i - 2] = { name = words[i] } end
	end
end

local function obey(line)
	local words = {}
	for word in line:gmatch("%S+") do words[#words + 1] = word end
	local action = table.remove(words, 1)
	if action == "join" then join(words) end
	if action == "leave" then
		local id = idOf(words[1])
		if id then leave(id) end
	end
end

M.onTick = function()
	ticks = ticks + 1
	if ticks == 3 then
		invent()
		for _, words in ipairs(FIRST) do obey("join " .. words) end
		io.open(FILE, "w"):close() -- what was asked for before the start is over
	end
	local file = ticks > 3 and io.open(FILE, "r")
	if not file then return end
	file:seek("set", position)
	for line in file:lines() do obey(line) end
	position = file:seek("end")
	file:close()
end

return M
