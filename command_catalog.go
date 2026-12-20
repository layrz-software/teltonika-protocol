package teltonika

// cmdFamily is the set of command families that implement a command.
type cmdFamily uint8

const (
	// famFMB marks the FMB family set (FMB920, FMC920, FMC125, FMC130, ...).
	famFMB cmdFamily = 1 << iota
	// famFMC640 marks the FMC640 set.
	famFMC640
	// famBoth marks a command listed by both families.
	famBoth = famFMB | famFMC640
)

// cmdFlag is a property of a catalog entry.
type cmdFlag uint8

const (
	// fArgs marks a command that cannot be sent without arguments.
	fArgs cmdFlag = 1 << iota
	// fArgsFMB marks a command that needs arguments on the FMB family only.
	fArgsFMB
	// fNoResp marks a command the device never answers.
	fNoResp
	// fNoRespFMC640 marks a command the FMC640 does not answer.
	fNoRespFMC640
)

// CommandInfo describes one catalog entry. Obtain it with Info or Catalog.
type CommandInfo struct {
	// Command is the command keyword.
	Command Command
	// Group is the wiki section the command is listed in.
	Group CommandGroup
	// Syntax is the wire form with its arguments, for example "readio #". The
	// FMB family form is shown when the families differ.
	Syntax string

	fam   cmdFamily
	flags cmdFlag
}

// RequiresArgs reports whether the command cannot be sent without arguments on
// the given model. The typed builders of CommandBuilder produce those.
// getimeiccid, for example, needs a GSM number on the FMB family and none on the
// FMC640.
func (i CommandInfo) RequiresArgs(model Model) bool {
	if i.flags&fArgs != 0 {
		return true
	}
	return i.flags&fArgsFMB != 0 && model != ModelFMC640
}

// HasResponse reports whether a device of the given model answers the command.
// Every command is answered except cpureset and getrecord (both families) and
// lvcansimpletacho on the FMC640.
func (i CommandInfo) HasResponse(model Model) bool {
	if i.flags&fNoResp != 0 {
		return false
	}
	return i.flags&fNoRespFMC640 == 0 || model != ModelFMC640
}

// Catalog returns every known command, 85 in total, in wiki order (FMB family
// sections first, then the FMC640-only commands). The slice is a copy.
func Catalog() []CommandInfo {
	return append([]CommandInfo(nil), catalog...)
}

// Info returns the catalog entry of cmd. It reports false for an unknown
// command.
func Info(cmd Command) (CommandInfo, bool) {
	i, ok := commandIndex[cmd]
	return i, ok
}

// commandIndex maps a command to its catalog entry.
var commandIndex = func() map[Command]CommandInfo {
	m := make(map[Command]CommandInfo, len(catalog))
	for _, i := range catalog {
		m[i.Command] = i
	}
	return m
}()

// ci builds a catalog entry.
func ci(c Command, g CommandGroup, syntax string, fam cmdFamily, flags cmdFlag) CommandInfo {
	return CommandInfo{Command: c, Group: g, Syntax: syntax, fam: fam, flags: flags}
}

// catalog is the command list of the Teltonika wiki (read 2026-12-20): the FMB
// family page (69 commands) followed by the 16 commands only the FMC640 page
// lists.
var catalog = []CommandInfo{
	// Common.
	ci(CmdGetInfo, GroupCommon, "getinfo", famBoth, 0),
	ci(CmdGetVer, GroupCommon, "getver", famBoth, 0),
	ci(CmdGetStatus, GroupCommon, "getstatus", famBoth, 0),
	ci(CmdGetGPS, GroupCommon, "getgps", famBoth, 0),
	ci(CmdGetIO, GroupCommon, "getio", famBoth, 0),
	ci(CmdGGPS, GroupCommon, "ggps", famFMB, 0),
	ci(CmdReadIO, GroupCommon, "readio #", famBoth, fArgs),
	ci(CmdCPUReset, GroupCommon, "cpureset", famBoth, fNoResp),
	ci(CmdFWStats, GroupCommon, "fwstats", famFMB, 0),
	ci(CmdGetRecord, GroupCommon, "getrecord", famBoth, fNoResp),
	ci(CmdGetIMEICCID, GroupCommon, "getimeiccid #", famBoth, fArgsFMB),
	ci(CmdGetIMSI, GroupCommon, "getimsi", famFMB, 0),
	ci(CmdGetOps, GroupCommon, "getops", famFMB, 0),
	ci(CmdAllVer, GroupCommon, "allver", famFMB, 0),
	ci(CmdGetParam, GroupCommon, "getparam #[;#;#]", famBoth, fArgs),
	ci(CmdSetParam, GroupCommon, "setparam #:#[;#:#...]", famBoth, fArgs),
	ci(CmdFlush, GroupCommon, "flush IMEI,APN,LOGIN,PASS,IP,PORT,MODE", famBoth, fArgs),
	ci(CmdCountRecs, GroupCommon, "countrecs", famFMB, 0),
	ci(CmdWebConnect, GroupCommon, "web_connect", famBoth, 0),
	ci(CmdDeleteRecords, GroupCommon, "deleterecords", famBoth, 0),
	ci(CmdSetDigOut, GroupCommon, "setdigout ## Y1 Y2 Z1 Z2", famBoth, fArgs),
	ci(CmdClearDigOutPrio, GroupCommon, "cleardigoutprio ###", famFMB, fArgs),
	ci(CmdSetIgnDigOut, GroupCommon, "setigndigout ### Y1 Y2 Y3", famFMB, fArgs),
	ci(CmdBattery, GroupCommon, "battery", famFMB, 0),
	ci(CmdWDLog, GroupCommon, "wdlog", famFMB, 0),
	ci(CmdDefaultCfg, GroupCommon, "defaultcfg", famBoth, 0),
	ci(CmdSetKey, GroupCommon, "setkey <old> <new>", famFMB, fArgs),
	ci(CmdDelKey, GroupCommon, "delkey <old>", famFMB, fArgs),
	ci(CmdBBRead, GroupCommon, "bbread [#]", famFMB, 0),
	ci(CmdBBInfo, GroupCommon, "bbinfo [#]", famFMB, 0),
	ci(CmdSDFormat, GroupCommon, "sdformat", famFMB, 0),
	// Bluetooth.
	ci(CmdBTGetList, GroupBluetooth, "btgetlist #", famFMB, fArgs),
	ci(CmdBTScan, GroupBluetooth, "btscan", famFMB, 0),
	ci(CmdBTVisible, GroupBluetooth, "btvisible #", famFMB, fArgs),
	ci(CmdBTRelease, GroupBluetooth, "btrelease [#]", famFMB, 0),
	ci(CmdBTUnpair, GroupBluetooth, "btunpair all|<MAC>", famFMB, fArgs),
	// Features.
	ci(CmdFCReset, GroupFeatures, "fc_reset", famFMB, 0),
	ci(CmdTowingReact, GroupFeatures, "towingreact", famFMB, 0),
	ci(CmdAutoCalibrateGet, GroupFeatures, "auto_calibrate:get", famFMB, 0),
	ci(CmdOdoSet, GroupFeatures, "odoset:#", famBoth, fArgs),
	ci(CmdOdoGet, GroupFeatures, "odoget", famBoth, 0),
	ci(CmdGo2Sleep, GroupFeatures, "go2sleep", famFMB, 0),
	ci(CmdOnDemandTracking, GroupFeatures, "on_demand_trackingX", famBoth, fArgs),
	// OBD.
	ci(CmdOBDInfo, GroupOBD, "obdinfo", famFMB, 0),
	ci(CmdOEMOBDInfo, GroupOBD, "oemobdinfo", famFMB, 0),
	ci(CmdFaultCodes, GroupOBD, "faultcodes", famFMB, 0),
	ci(CmdClearDTC, GroupOBD, "cleardtc", famFMB, 0),
	ci(CmdOEMReset, GroupOBD, "oemreset", famFMB, 0),
	ci(CmdGetVIN, GroupOBD, "getvin", famFMB, 0),
	ci(CmdOBDOEMDataSourceGet, GroupOBD, "obdoemdatasource:get:#", famFMB, fArgs),
	ci(CmdOBDOEMDataSourceSet, GroupOBD, "obdoemdatasource:set:#:#", famFMB, fArgs),
	// CAN adapter.
	ci(CmdLVCANSetProg, GroupCAN, "lvcansetprog #", famBoth, fArgs),
	ci(CmdLVCANGetProg, GroupCAN, "lvcangetprog", famBoth, 0),
	ci(CmdLVCANGetInfo, GroupCAN, "lvcangetinfo", famBoth, 0),
	ci(CmdLVCANSimpleTacho, GroupCAN, "lvcansimpletacho 0|1", famBoth, fArgs|fNoRespFMC640),
	ci(CmdLVCANClear, GroupCAN, "lvcanclear 0|1|2", famBoth, fArgs),
	ci(CmdLVCANFaultCodes, GroupCAN, "lvcanfaultcodes", famFMB, 0),
	ci(CmdLVCANOpenAllDoors, GroupCAN, "lvcanopenalldoors", famFMB, 0),
	ci(CmdLVCANCloseAllDoors, GroupCAN, "lvcanclosealldoors", famFMB, 0),
	ci(CmdLVCANOpenTrunk, GroupCAN, "lvcanopentrunk", famFMB, 0),
	ci(CmdLVCANBlockEngine, GroupCAN, "lvcanblockengine", famFMB, 0),
	ci(CmdLVCANUnblockEngine, GroupCAN, "lvcanunblockengine", famFMB, 0),
	ci(CmdLVCANTurningLights, GroupCAN, "lvcanturninglights", famFMB, 0),
	ci(CmdLVCANHorn, GroupCAN, "lvcanhorn", famFMB, 0),
	ci(CmdLVCANSetting, GroupCAN, "lvcansetting:#,#", famFMB, fArgs),
	ci(CmdLVCANRefresh, GroupCAN, "lvcanrefresh", famFMB, 0),
	ci(CmdLVCANReset, GroupCAN, "lvcanreset", famFMB, 0),
	ci(CmdLVCANCheck, GroupCAN, "lvcancheck", famFMB, 0),
	ci(CmdLVCANDTCClear, GroupCAN, "lvcandtcclear", famFMB, 0),
	// FMC640 only.
	ci(CmdGetCfgTime, GroupCommon, "getcfgtime", famFMC640, 0),
	ci(CmdGetNMEAInfo, GroupCommon, "getnmeainfo", famFMC640, 0),
	ci(CmdCANInfo, GroupCommon, "can_info", famFMC640, 0),
	ci(CmdTachoCheck, GroupCommon, "tachocheck", famFMC640, 0),
	ci(CmdTachoConnect, GroupCommon, "tacho_connect", famFMC640, 0),
	ci(CmdBanList, GroupCommon, "banlist", famFMC640, 0),
	ci(CmdCrashLog, GroupCommon, "crashlog", famFMC640, 0),
	ci(CmdDeleteAllSMS, GroupCommon, "delete_all_sms", famFMC640, 0),
	ci(CmdBRAMInfo, GroupCommon, "braminfo", famFMC640, 0),
	ci(CmdGetGNSS, GroupCommon, "getgnss", famFMC640, 0),
	ci(CmdResetLimits, GroupCommon, "resetlimits", famFMC640, 0),
	ci(CmdGetLimits, GroupCommon, "getlimits", famFMC640, 0),
	ci(CmdScanFMS, GroupCommon, "scanfms", famFMC640, 0),
	ci(CmdScanEVFMS, GroupCommon, "scanevfms", famFMC640, 0),
	ci(CmdKLineCheck, GroupCommon, "klinecheck", famFMC640, 0),
	ci(CmdODInfo, GroupFeatures, "odinfo", famFMC640, 0),
}
