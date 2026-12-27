package web

import (
	"regexp"
	"slices"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/game"
)

// command is something the website may have done in the game, through the WebBridge.
type command struct {
	right string
	check func(args []any) ([]any, error)
	label string // how the log calls it
}

// The keys are functions of CEI, or of WebBridge.lua if they are written in lower case.
var commands = map[string]command{
	"say":       {auth.Players, args(someText), "Announcement"},
	"countdown": {auth.Players, args(), "Countdown"},
	"race":      {auth.Players, args(), "Race start"},

	"CEIKick":            {auth.Players, args(name, text), "Kicked"},
	"CEIBan":             {auth.Players, args(name, text), "Banned"},
	"CEITempBan":         {auth.Players, args(name, number(0, 3650), text), "Timed ban"},
	"CEIUnban":           {auth.Players, args(name), "Unbanned"},
	"CEIMute":            {auth.Players, args(name, text), "Muted"},
	"CEIUnmute":          {auth.Players, args(name), "Unmuted"},
	"CEIWhitelist":       {auth.Players, whitelist, "Whitelist"},
	"CEISetGroup":        {auth.Players, args(name, group), "Group"},
	"CEISetPerm":         {auth.Players, args(name, level), "Level"},
	"CEISetUIPerm":       {auth.Players, args(name, interfaces), "CEI level"},
	"CEISetResetPerm":    {auth.Players, args(name, boolean), "Reset exemption"},
	"CEISetTeleportPerm": {auth.Players, args(name, boolean), "Teleport right"},
	"CEIRemoveVehicle":   {auth.Players, args(playerID, playerID, text), "Car removed"},
	"CEIToggleIgnition":  {auth.Players, args(playerID, inQuotes(playerID), boolean), "Ignition"},
	"CEIToggleLock":      {auth.Players, args(playerID, inQuotes(playerID), boolean), "Car frozen"},
	"forget":             {auth.Players, args(name), "Player deleted"},

	"CEISetEnv": {auth.Sky, environment, "Environment"},

	"CEIToggleSpawn":             {auth.Rules, args(), "Spawning toggled"},
	"CEISetNewGroup":             {auth.Rules, args(word), "Group created"},
	"delgroup":                   {auth.Rules, args(word), "Group deleted"},
	"CEISetGroupPerms":           {auth.Rules, after(group, setting(groupSettings)), "Group right"},
	"CEISetNewVehiclePermsLevel": {auth.Rules, args(inQuotes(level)), "Car limit step"},
	"CEISetVehiclePerms":         {auth.Rules, args(inQuotes(level), level), "Car limit"},
	"CEIRemoveVehiclePermsLevel": {auth.Rules, args(inQuotes(level)), "Car limit step removed"},
	"CEISetNewSpawnPerm":         {auth.Rules, args(inQuotes(level)), "Spawn step"},
	"CEISetSpawnPerm":            {auth.Rules, args(inQuotes(level), boolean), "Spawn right"},
	"CEIRemoveSpawnPerm":         {auth.Rules, args(inQuotes(level)), "Spawn step removed"},
	"CEISetNewSendMessagePerm":   {auth.Rules, args(inQuotes(level)), "Chat step"},
	"CEISetSendMessagePerm":      {auth.Rules, args(inQuotes(level), boolean), "Chat right"},
	"CEIRemoveSendMessagePerm":   {auth.Rules, args(inQuotes(level)), "Chat step removed"},
	"CEISetNewVehiclePerm":       {auth.Rules, args(part), "Car rule"},
	"CEISetVehiclePermLevel":     {auth.Rules, args(part, level), "Car rule"},
	"delvehicle":                 {auth.Rules, args(part), "Car rule removed"},
	"CEISetNewVehiclePart":       {auth.Rules, args(part, part), "Part rule"},
	"CEISetVehiclePartLevel":     {auth.Rules, args(part, part, level), "Part rule"},
	"CEIRemoveVehiclePart":       {auth.Rules, args(part, part), "Part rule removed"},
	"CEISetRestrictions":         {auth.Rules, restriction, "Restriction"},
	"votekick":                   {auth.Rules, args(number(0.1, 1)), "Vote kick share"},
	"CEINametagSetting":          {auth.Rules, nameTags, "Name tags"},
	"CEISetNametagWhitelist":     {auth.Rules, args(name), "Name tag exemption"},
	"CEIRemoveNametagWhitelist":  {auth.Rules, args(name), "Name tag exemption removed"},

	"setcfg":                 {auth.Settings, setting(serverSettings), "Server settings"},
	"CEISetMaxActivePlayers": {auth.Settings, args(integer(1, 200)), "Max. active players"},
	"CEISetInterface":        {auth.Settings, args(word, integer(0, 5)), "CEI right"},
	"CEISetWelcome":          {auth.Settings, args(boolean), "Greeting"},
	"CEISetDefaultState":     {auth.Settings, args(boolean), "CEI window"},
}

var groupSettings = map[string]check{
	"level": level, "UI": interfaces, "whitelisted": boolean, "muted": boolean, "banned": boolean,
}

var serverSettings = map[string]check{
	"Name": someText, "Description": someText, "Map": matching(mapFile, "Invalid map"),
	"MaxPlayers": integer(1, 200), "MaxCars": integer(1, 1000), "Private": boolean, "Debug": boolean,
}

// ---------------------------------------------------------------- Checking arguments

var errInput = invalid("Invalid input")

// args checks a fixed number of arguments one by one.
func args(checks ...check) func([]any) ([]any, error) {
	return func(given []any) ([]any, error) {
		if len(given) != len(checks) {
			return nil, errInput
		}
		clean := make([]any, len(given))
		for i, c := range checks {
			var err error
			if clean[i], err = c(given[i]); err != nil {
				return nil, err
			}
		}
		return clean, nil
	}
}

// setting checks a name and a value whose kind depends on the name.
func setting(kinds map[string]check) func([]any) ([]any, error) {
	return func(given []any) ([]any, error) {
		if len(given) != 2 {
			return nil, errInput
		}
		c, ok := kinds[asText(given[0])]
		if !ok {
			return nil, invalid("Unknown setting")
		}
		value, err := c(given[1])
		return []any{given[0], value}, err
	}
}

// after checks the first argument separately from the others.
func after(first check, others func([]any) ([]any, error)) func([]any) ([]any, error) {
	return func(given []any) ([]any, error) {
		if len(given) == 0 {
			return nil, errInput
		}
		head, err := first(given[0])
		if err != nil {
			return nil, err
		}
		rest, err := others(given[1:])
		return append([]any{head}, rest...), err
	}
}

func whitelist(given []any) ([]any, error) {
	if len(given) == 1 {
		return args(oneOf("enable", "disable"))(given)
	}
	return args(oneOf("add", "remove"), name)(given)
}

// nameTags turns hiding on or off, or sets after how many seconds names disappear.
func nameTags(given []any) ([]any, error) {
	if len(given) == 1 && (given[0] == true || given[0] == false) {
		return given, nil
	}
	return args(integer(1, 86400))(given)
}

var environmentKinds = map[string]check{
	"controlSun": boolean, "timePlay": boolean, "controlWeather": boolean, "controlSimSpeed": boolean, "controlGravity": boolean, "useTempCurve": boolean,
	"precipType": oneOf("rain_medium", "rain_drop", "Snow_menu"),

	"ToD": number(0, 1), "dayLength": number(1, 14400), "dayScale": number(0.01, 100), "nightScale": number(0.01, 100),
	"sunAzimuthOverride": number(0, 6.25), "sunSize": number(0, 100), "sunLightBrightness": number(0, 10), "skyBrightness": number(0, 200),
	"rayleighScattering": number(0.0001, 0.15), "flareScale": number(0, 25), "occlusionScale": number(0, 1), "exposure": number(0, 3),
	"moonAzimuth": number(0, 360), "moonElevation": number(0, 360), "moonScale": number(0.005, 1),
	"visibleDistance": number(1000, 32000), "shadowDistance": number(0, 12800), "shadowSoftness": number(-10, 10), "shadowSplits": number(0, 4),
	"shadowTexSize": number(32, 2048), "shadowLogWeight": number(0.001, 0.999),

	"fogDensity": number(0, 0.2), "fogDensityOffset": number(0, 100), "fogAtmosphereHeight": number(0, 10000),
	"cloudCover": number(0, 5), "cloudHeight": number(0, 20), "cloudSpeed": number(0, 10), "cloudExposure": number(0, 10),
	"cloudCoverOne": number(0, 5), "cloudHeightOne": number(0, 20), "cloudSpeedOne": number(0, 10), "cloudExposureOne": number(0, 10),
	"rainDrops": number(0, 20000), "dropSize": number(0, 2), "dropMinSpeed": number(0, 2), "dropMaxSpeed": number(0, 2),
	"windMag": number(0, 100), "windDir": number(0, 360),

	"simSpeed": number(0.01, 5), "gravityRate": number(-280, 10), "teleportTimeout": number(0, 60),
	"tempCurveNoon": number(-50, 50), "tempCurveDusk": number(-50, 50), "tempCurveMidnight": number(-50, 50), "tempCurveDawn": number(-50, 50),
}

// environment accepts a setting with its value or with "default". Some names reset a whole section.
func environment(given []any) ([]any, error) {
	if len(given) == 2 && given[1] == "default" {
		key := asText(given[0])
		_, known := environmentKinds[key]
		if known || slices.Contains([]string{"all", "allSun", "allWeather"}, key) {
			return given, nil
		}
	}
	return setting(environmentKinds)(given)
}

// restrictionKinds are sorted by the section of CEI they belong to.
var restrictionKinds = map[string]map[string]check{
	"boost":    {"boost": boolean},
	"voteKick": {"voteKick_enabled": boolean},
	"CEN": {
		"toggleConsoleNG": boolean, "editorToggle": boolean, "editorSafeModeToggle": boolean, "objectEditorToggle": boolean, "nodegrabberRender": boolean,
	},
	"reset": {
		"control": boolean, "enabled": boolean, "timeout": integer(0, 3600), "messageDuration": integer(0, 3600),
		"title": someText, "elapsedMessage": someText, "message": someText, "disabledMessage": someText,
		"reset_physics": boolean, "reset_all_physics": boolean, "reload_vehicle": boolean, "reload_all_vehicles": boolean,
		"recover_vehicle": boolean, "recover_vehicle_alt": boolean, "recover_to_last_road": boolean, "loadHome": boolean, "saveHome": boolean,
		"dropPlayerAtCamera": boolean, "dropPlayerAtCameraNoReset": boolean, "goto_checkpoint": boolean,
	},
}

// restriction checks name, value and section.
func restriction(given []any) ([]any, error) {
	if len(given) != 3 {
		return nil, errInput
	}
	section := asText(given[2])
	if section == "reset" && given[0] == "all" && given[1] == "default" {
		return given, nil
	}
	clean, err := setting(restrictionKinds[section])(given[:2])
	if err != nil {
		return nil, err
	}
	return append(clean, section), nil
}

// ---------------------------------------------------------------- Ranks and answers

// moderates lists the commands that say something about one player, named in the first argument.
var moderates = []string{
	"CEIKick", "CEIBan", "CEITempBan", "CEIUnban", "CEIMute", "CEIUnmute",
	"CEISetGroup", "CEISetPerm", "CEISetUIPerm", "CEISetResetPerm", "CEISetTeleportPerm", "forget",
}

// target names the player a command decides about, if there is one.
func target(function string, args []any) string {
	switch {
	case slices.Contains(moderates, function):
		return asText(args[0])
	case function == "CEIWhitelist" && args[0] == "remove":
		return asText(args[1])
	}
	return ""
}

// rankOf is the highest level that applies to a player, be it the own one or that of the group.
// CEI protects higher ranks only while they are online, so BeamServ-UI checks it itself.
func rankOf(state *game.State, player string) float64 {
	type entry struct {
		Name  string `json:"name"`
		Group string `json:"group"`
		Level any    `json:"level"` // missing for most players
	}
	groups := game.LuaList[entry](state.Content["groups"])
	everybody := append(game.LuaList[entry](state.Content["known"]), game.LuaList[entry](state.Content["players"])...)
	highest := 0.0
	raise := func(level any) {
		if f, ok := level.(float64); ok {
			highest = max(highest, f)
		}
	}
	for _, p := range everybody {
		if !strings.EqualFold(p.Name, player) {
			continue
		}
		raise(p.Level)
		for _, g := range groups {
			if g.Name == p.Group {
				raise(g.Level)
			}
		}
	}
	return highest
}

const tooHigh = "This player has a higher rank than you"

var luaError = regexp.MustCompile(`attempt to|nil value`)

// readable turns answers of CEI into something people understand.
func readable(message string) string {
	switch {
	case strings.Contains(message, "cannot affect"), strings.Contains(message, "exceeds your own"):
		return tooHigh
	case message == "", len(message) >= 120, luaError.MatchString(message):
		return "That did not work"
	}
	return message
}

// Arguments that the log shows in other words.
var inWords = map[string]string{"add": "Added", "remove": "Removed", "enable": "On", "disable": "Off", "true": "On", "false": "Off"}

// describe writes arguments for the log.
func describe(args []any) string {
	words := make([]string, len(args))
	for i, a := range args {
		words[i] = asText(a)
		if better, ok := inWords[words[i]]; ok {
			words[i] = better
		}
	}
	return strings.Join(words, " · ")
}
