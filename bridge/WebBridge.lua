-- WebBridge connects BeamServ-UI with Cobalt Essentials and CEI.
-- It takes console commands "webbridge <hex-json>" and writes the state to WebBridge/state.json.
-- CEI.lua and Cobalt stay as they are: everything runs through the functions CEI has anyway.

local M = {}
M.COBALT_VERSION = "1.7.6"

local BRIDGE_VERSION = 3
local PREFIX = "webbridge "
local DIR = "WebBridge"
local FILE = DIR .. "/state.json"
local CFG = "ServerConfig.toml"
local FAKE_ID = -7 -- invisible sender, exists only while a command runs
local HEARTBEAT = 15

local startTime = os.time()
local lastBody, lastWrite, tickCount = nil, 0, 0
local acks = {}

-- No other functions of CEI can be reached.
local ALLOWED = {}
for _, name in ipairs({
	"CEIKick", "CEIBan", "CEIUnban", "CEITempBan", "CEIMute", "CEIUnmute", "CEIWhitelist",
	"CEISetGroup", "CEISetPerm", "CEISetUIPerm", "CEISetResetPerm", "CEISetTeleportPerm",
	"CEIRemoveVehicle", "CEIToggleIgnition", "CEIToggleLock", "CEIToggleSpawn",
	"CEISetEnv", "CEISetNewGroup", "CEISetGroupPerms",
	"CEISetSpawnPerm", "CEIRemoveSpawnPerm", "CEISetNewSpawnPerm",
	"CEISetSendMessagePerm", "CEIRemoveSendMessagePerm", "CEISetNewSendMessagePerm",
	"CEISetVehiclePerms", "CEISetNewVehiclePermsLevel", "CEIRemoveVehiclePermsLevel",
	"CEISetNewVehiclePerm", "CEISetVehiclePermLevel",
	"CEISetNewVehiclePart", "CEISetVehiclePartLevel", "CEIRemoveVehiclePart",
	"CEISetRestrictions", "CEISetInterface", "CEISetWelcome", "CEISetDefaultState",
	"CEISetNametagWhitelist", "CEIRemoveNametagWhitelist", "CEINametagSetting",
	"CEISetMaxActivePlayers", "CEIRaceInclude", "CEIPreRace",
}) do ALLOWED[name] = true end

local BY_NAME = {}
for _, name in ipairs({ "CEIKick", "CEIBan", "CEIUnban", "CEITempBan", "CEIMute", "CEIUnmute", "CEIWhitelist",
	"CEISetGroup", "CEISetPerm", "CEISetUIPerm", "CEISetResetPerm", "CEISetTeleportPerm" }) do BY_NAME[name] = true end

---------------------------------------------------------------------------------------------------- Helpers

-- reads local tables of CEI (only setcfg changes one, config.server)
local function upvalue(fn, wanted)
	if type(fn) ~= "function" then return nil end
	local i = 1
	while true do
		local name, value = debug.getupvalue(fn, i)
		if name == nil then return nil end
		if name == wanted then return value end
		i = i + 1
	end
end

local function getTable(db, tbl)
	local ok, res = pcall(CobaltDB.getTable, db, tbl)
	return ok and type(res) == "table" and res or {}
end

local function getTables(db)
	local ok, res = pcall(CobaltDB.getTables, db)
	return ok and type(res) == "table" and res or {}
end

local function scalars(source)
	local out = {}
	for k, v in pairs(source or {}) do
		local t = type(v)
		if type(k) == "string" and not k:find("_default$") and (t == "string" or t == "number" or t == "boolean") then
			out[k] = v
		end
	end
	return out
end

local function levelList(tableName)
	local out = {}
	for level, value in pairs(getTable("permissions", tableName)) do
		if level ~= "description" then out[#out + 1] = { level = tonumber(level) or level, value = value } end
	end
	table.sort(out, function(a, b) return (tonumber(a.level) or 0) < (tonumber(b.level) or 0) end)
	return out
end

---------------------------------------------------------------------------------------------------- State

local function collectPlayers()
	local out = {}
	for id, p in pairs(players) do
		if id ~= FAKE_ID then
			local cars = {}
			for vid, v in pairs(p.vehicles or {}) do
				if type(v) == "table" then cars[#cars + 1] = { id = vid, name = tostring(v.name or "?") } end
			end
			table.sort(cars, function(a, b) return a.id < b.id end)
			local perm = p.permissions
			out[#out + 1] = {
				id = id, name = p.name, stage = tostring(p.connectStage), guest = p.guest == true,
				joined = math.floor((p.joinTime or 0) / 1000), beammp = p.beammp and tostring(p.beammp) or nil,
				level = perm.level, group = perm.group, ui = perm.UI,
				muted = perm.muted == true, whitelisted = perm.whitelisted == true, vehicles = cars,
			}
		end
	end
	table.sort(out, function(a, b) return a.id < b.id end)
	return out
end

local function collectDatabase()
	local out, seen, groups = {}, {}, {}
	local function entry(name)
		if not seen[name] then
			seen[name] = { name = name }
			out[#out + 1] = seen[name]
		end
		return seen[name]
	end
	for _, name in pairs(getTables("playerPermissions")) do
		local t = getTable("playerPermissions", name)
		if name:sub(1, 6) == "group:" then
			local g = scalars(t)
			g.name = name:sub(7)
			groups[#groups + 1] = g
		else
			if next(t) ~= nil then -- a deleted player leaves an empty entry behind
				local e = entry(name)
				e.whitelisted, e.banned, e.muted = t.whitelisted, t.banned, t.muted
				e.banReason, e.muteReason = t.banReason, t.muteReason
				e.level, e.group, e.ui = t.level, t.group, t.UI
			end
		end
	end
	for _, file in pairs(FS.ListFiles(pluginPath .. "/CobaltDB/playersDB") or {}) do
		local name = file:match("^(.+)%.json$")
		-- plain numbers are BeamMP IDs, which CEI stores additionally
		if name and not tonumber(name) then
			local t = getTable("playersDB/" .. name, "tempBan")
			local e = entry(name)
			e.known = true
			if tonumber(t.value) and t.value > os.time() then e.tempBan = math.floor(t.value) end
			if getTable("playersDB/" .. name, "resetExempt").value == true then e.resetExempt = true end
			if getTable("playersDB/" .. name, "teleport").value == true then e.teleport = true end
		end
	end
	table.sort(out, function(a, b) return a.name:lower() < b.name:lower() end)
	table.sort(groups, function(a, b) return (tonumber(a.level) or 0) < (tonumber(b.level) or 0) end)
	return out, groups
end

local function collectVehicles()
	local out = {}
	for _, name in pairs(getTables("vehicles")) do
		local parts, level = {}, nil
		for k, v in pairs(getTable("vehicles", name)) do
			if k == "level" then level = v
			elseif k:sub(1, 10) == "partlevel:" then parts[#parts + 1] = { name = k:sub(11), level = v } end
		end
		table.sort(parts, function(a, b) return a.name < b.name end)
		-- CEI cannot delete entries properly, so one without a level counts as removed
		if level ~= nil then out[#out + 1] = { name = name, level = level, parts = parts } end
	end
	table.sort(out, function(a, b) return a.name < b.name end)
	return out
end

local function collect()
	local ceiConfig = upvalue(CEISetCfg, "config") or {}
	local environment = scalars(upvalue(CEISetEnv, "environment"))
	if environment.ToD then environment.ToD = math.floor(environment.ToD * 10000 + 0.5) / 10000 end
	local restrictions = ceiConfig.restrictions or {}
	local known, groups = collectDatabase()
	local nametagWhitelist = {}
	for k in pairs(getTable("nametags", "nametagsWhitelist")) do
		if k ~= "description" then nametagWhitelist[#nametagWhitelist + 1] = k end
	end
	table.sort(nametagWhitelist)
	local cobalt = ceiConfig.cobalt or {}
	return {
		version = BRIDGE_VERSION, cei = environment.ToD ~= nil,
		server = {
			name = beamMPconfig.Name, description = beamMPconfig.Description, map = beamMPconfig.Map,
			maxPlayers = beamMPconfig.MaxPlayers, maxCars = beamMPconfig.MaxCars,
			private = (ceiConfig.server or {}).private == true, debug = (ceiConfig.server or {}).debug == true,
		},
		players = collectPlayers(), known = known, groups = groups, vehicles = collectVehicles(),
		env = environment, envDefaults = scalars(upvalue(CEISetEnv, "environmentDefaults")),
		whitelist = config.enableWhitelist.value == true, maxActive = config.maxActivePlayers.value,
		caps = levelList("vehicleCap"), spawn = levelList("spawnVehicles"), chat = levelList("sendMessage"),
		spawnLocked = (cobalt.permissions or {}).tempSpawnToggle == true,
		reset = scalars(restrictions.reset), cen = scalars(restrictions.CEN),
		boost = restrictions.boost == true,
		voteKick = { enabled = (restrictions.voteKick or {}).voteKick_enabled == true, percent = (cobalt.voteKick or {}).kickPercent },
		interface = scalars(cobalt.interface),
		nametags = { blocked = getTable("nametags", "blockingEnabled").value == true,
			timeout = getTable("nametags", "blockingTimeout").value, whitelist = nametagWhitelist },
		acks = acks,
	}
end

local function writeState(force)
	local body = Util.JsonEncode(collect())
	local now = os.time()
	if not force and body == lastBody and now - lastWrite < HEARTBEAT then return end
	local file = io.open(FILE .. ".tmp", "w")
	if not file then return end
	file:write('{"ts":' .. now .. ',"up":' .. (now - startTime) .. ',"age":' .. math.floor(ageTimer:GetCurrent()) .. ',"state":' .. body .. "}")
	file:close()
	os.rename(FILE .. ".tmp", FILE)
	lastBody, lastWrite = body, now
end

---------------------------------------------------------------------------------------------------- Commands

local SETTINGS = { Debug = "boolean", Private = "boolean", MaxCars = "number", MaxPlayers = "number", Map = "string", Name = "string", Description = "string" }
local CEI_KEYS = { Debug = "debug", Private = "private", MaxCars = "maxCars", MaxPlayers = "maxPlayers", Map = "map", Name = "name", Description = "description" }

-- Changes exactly one line in [General]. Comments and the AuthKey are not touched.
local function writeSetting(key, value)
	local file = io.open(CFG, "r")
	if not file then return false end
	local text = file:read("*a")
	file:close()
	local literal = tostring(value)
	if type(value) == "string" then
		literal = '"' .. value:gsub("\\", "\\\\"):gsub('"', '\\"') .. '"'
	end
	local out, section, done = {}, "", false
	for line in (text:gsub("\n?$", "\n")):gmatch("(.-)\n") do
		local head = line:match("^%s*%[([^%]]+)%]")
		if head then section = head end
		if section == "General" and not done and line:match("^%s*" .. key .. "%s*=") then
			line = key .. " = " .. literal
			done = true
		end
		out[#out + 1] = line
	end
	if not done then return false end
	file = io.open(CFG .. ".webbridge", "w")
	if not file then return false end
	file:write(table.concat(out, "\n") .. "\n")
	file:close()
	return os.rename(CFG .. ".webbridge", CFG) and true or false
end

local OWN = {}

-- CEI 0.8.9 needs tempPlayers[name].player_id for the race start, but never sets it.
-- Without it, onTick of CEI fails every second during a race until the server restarts.
local function fixRace()
	local temp = upvalue(CEIRaceInclude, "tempPlayers")
	if not temp then return false end
	for id, name in pairs(MP.GetPlayers() or {}) do
		if temp[name] then temp[name].player_id = id end
	end
	-- somebody who left must not stop the countdown of the others
	for _, entry in pairs(temp) do
		if entry.includeInRace and not (entry.player_id and MP.IsPlayerConnected(entry.player_id)) then entry.includeInRace = false end
	end
	return true
end

function OWN.say(args)
	MP.SendChatMessage(-1, tostring(args[1]))
end

function OWN.countdown()
	CC.countdown()
end

function OWN.race()
	if not fixRace() then error("CEI is not ready") end
	for id in pairs(players) do
		if id ~= FAKE_ID and players[id].connectStage == "connected" then
			CEIRaceInclude(FAKE_ID, Util.JsonEncode({ true, players[id].name }))
			-- like the race button of CEI: all cars stand still until CEI lets go at the start
			for vid in pairs(players[id].vehicles or {}) do
				MP.TriggerClientEventJson(-1, "CEIToggleLock", { id, tostring(vid), true })
			end
		end
	end
	fixRace()
	CEIPreRace(FAKE_ID, "[]")
end

function OWN.setcfg(args)
	local key, value = args[1], args[2]
	if SETTINGS[key] == nil or type(value) ~= SETTINGS[key] then error("Invalid value") end
	if type(value) == "number" then
		value = math.floor(value)
		if value < 0 or value > 1000 then error("Invalid number") end
	elseif type(value) == "string" and (value:find("%c") or value == "") then
		error("Invalid value")
	end
	if not writeSetting(key, value) then error("ServerConfig.toml cannot be written") end
	beamMPconfig[key] = value
	local ceiConfig = upvalue(CEISetCfg, "config")
	if ceiConfig and ceiConfig.server then ceiConfig.server[CEI_KEYS[key]] = value end
	if CEIConfigForceUpdate then CEIConfigForceUpdate() end
end

function OWN.votekick(args)
	local percent = tonumber(args[1])
	if not percent or percent < 0.1 or percent > 1 then error("Invalid number") end
	CobaltDB.set("voteKick", "kickPercent", "value", percent)
	local ceiConfig = upvalue(CEISetCfg, "config")
	if ceiConfig then ceiConfig.cobalt.voteKick.kickPercent = percent end
end

function OWN.delgroup(args)
	local name = tostring(args[1])
	for _, fixed in ipairs({ "default", "guest", "inactive", "mod", "admin", "owner" }) do
		if name == fixed then error("This group belongs to Cobalt") end
	end
	for _, player in pairs(getTables("playerPermissions")) do
		if getTable("playerPermissions", player).group == name then players.database[player].group = nil end
	end
	CEIRemoveGroup(FAKE_ID, Util.JsonEncode({ "group:" .. name }))
end

function OWN.delvehicle(args)
	local name = tostring(args[1])
	if name == "default" then error("The default entry stays") end
	for key in pairs(getTable("vehicles", name)) do CobaltDB.set("vehicles", name, key, nil) end
	CEIRemoveVehiclePerm(FAKE_ID, Util.JsonEncode({ name }))
end

-- Closes the file of a player and removes it.
local function dropFile(name)
	local file = pluginPath .. "/CobaltDB/playersDB/" .. name .. ".json"
	if not FS.Exists(file) then return end
	MP.TriggerLocalEvent("closeDatabase", "playersDB/" .. name)
	getTables("playerPermissions") -- answered in order, so the file is closed afterwards
	FS.Remove(file)
end

-- Forgets everything about a player: rights, group, whitelist. Whoever joins again starts anew.
function OWN.forget(args)
	local name = tostring(args[1])
	if not name:match("^[%w_%-%. ]+$") or name:find("..", 1, true) or tonumber(name) or #name > 40 then error("Invalid name") end
	for id, player in pairs(players) do
		if id ~= FAKE_ID and player.name == name then error("This player is online") end
	end
	local rights = getTable("playerPermissions", name)
	local tempBan = getTable("playersDB/" .. name, "tempBan").value
	if rights.banned == true or (tonumber(tempBan) or 0) > os.time() then error("Lift the ban first") end
	local id = getTable("playersDB/" .. name, "beammp").value
	for key in pairs(rights) do CobaltDB.set("playerPermissions", name, key, nil) end
	dropFile(name)
	-- CEI keeps a second file named after the BeamMP ID
	if id and tostring(id):match("^%d+$") and getTable("playersDB/" .. id, "banned").value ~= true then dropFile(tostring(id)) end
end

function OWN.ping() end

-- Answers that CEI would send to the sender in the chat go to the website.
local function withSender(level, user, fn)
	local replies = {}
	local realChat, realEvent, realEventJson = MP.SendChatMessage, MP.TriggerClientEvent, MP.TriggerClientEventJson
	MP.SendChatMessage = function(id, message, ...)
		if id == FAKE_ID then replies[#replies + 1] = tostring(message) return end
		return realChat(id, message, ...)
	end
	MP.TriggerClientEvent = function(id, ...) if id ~= FAKE_ID then return realEvent(id, ...) end end
	MP.TriggerClientEventJson = function(id, ...) if id ~= FAKE_ID then return realEventJson(id, ...) end end
	players[FAKE_ID] = {
		playerID = FAKE_ID, name = "Web: " .. user, connectStage = "web", guest = false, joinTime = 0,
		vehicles = {}, gamemode = { mode = 0, queue = 0, locked = true, source = "web" },
		permissions = { level = level, UI = level > 100 and 1000 or 4, group = level > 100 and "owner" or "admin", whitelisted = true },
	}
	local ok, err = pcall(fn)
	players[FAKE_ID] = nil
	MP.SendChatMessage, MP.TriggerClientEvent, MP.TriggerClientEventJson = realChat, realEvent, realEventJson
	return ok, err, replies
end

local function run(line)
	local raw = line:match("^(%x+)$")
	if not raw or #raw % 2 ~= 0 then return "WebBridge: invalid" end
	local cmd = Util.JsonDecode((raw:gsub("%x%x", function(h) return string.char(tonumber(h, 16)) end)))
	if type(cmd) ~= "table" or type(cmd.f) ~= "string" or type(cmd.i) ~= "string" then return "WebBridge: invalid" end
	local args = type(cmd.d) == "table" and cmd.d or {}
	local fn
	if OWN[cmd.f] then
		fn = function() OWN[cmd.f](args) end
	elseif ALLOWED[cmd.f] and type(_G[cmd.f]) == "function" then
		fn = function() _G[cmd.f](FAKE_ID, Util.JsonEncode(args)) end
	else
		fn = function() error("Unknown command") end
	end
	local user = tostring(cmd.u or "?")
	if BY_NAME[cmd.f] then
		-- names become file names, and CEI does not always create the file of an unknown player itself
		local name = tostring(cmd.f == "CEIWhitelist" and args[2] or args[1])
		if not name:match("^[%w_%-%. ]+$") or name:find("..", 1, true) or tonumber(name) or #name > 40 then
			if not (cmd.f == "CEIWhitelist" and args[2] == nil) then return "WebBridge: invalid name" end
		elseif cmd.f ~= "CEIWhitelist" then
			CobaltDB.new("playersDB/" .. name)
		end
	end
	local ok, err, replies = withSender(tonumber(cmd.l) or 10, user, fn)
	acks[#acks + 1] = { i = cmd.i, ok = ok and #replies == 0, msg = ok and replies[1] or (not ok and tostring(err):gsub("^.-:%d+: ", "") or nil) }
	while #acks > 20 do table.remove(acks, 1) end
	pcall(writeState, true)
	return "WebBridge: " .. cmd.f .. " by " .. user .. (ok and " ok" or (" error: " .. tostring(err)))
end

function webBridgeInput(message)
	if message:sub(1, #PREFIX) ~= PREFIX then return nil end
	local ok, res = pcall(run, message:sub(#PREFIX + 1))
	return ok and res or ("WebBridge: error: " .. tostring(res))
end

---------------------------------------------------------------------------------------------------- Events

local function onInit()
	if not FS.Exists(DIR) then FS.CreateDirectory(DIR) end
	if not webBridgeRegistered then
		webBridgeRegistered = true
		MP.RegisterEvent("onConsoleInput", "webBridgeInput")
	end
	CElog("WebBridge v" .. BRIDGE_VERSION)
end

local function onTick()
	tickCount = tickCount + 1
	pcall(fixRace)
	if tickCount % 2 == 0 and tickCount > 4 then
		local ok, err = pcall(writeState, false)
		if not ok and tickCount % 120 == 0 then CElog("WebBridge state: " .. tostring(err), "WARN") end
	end
end

M.onInit = onInit
M.onTick = onTick

return M
