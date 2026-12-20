package teltonika

// Command identifies one Teltonika GPRS/SMS command by its keyword, which is
// what the device matches on the wire. The value is the keyword without
// arguments: "readio" stands for "readio <avlID>", "on_demand_tracking" for
// "on_demand_trackingX" and "odoset" for "odoset:#". Commands whose keyword
// carries a fixed suffix keep it ("auto_calibrate:get", "obdoemdatasource:get").
//
// General rules of the Teltonika wiki:
//
//   - Commands are case-sensitive and written in lower case.
//   - GPRS commands travel in Codec 12 (or Codec 14 addressed by IMEI).
//   - A GPRS command sent while the device is in Deep Sleep is not received;
//     in GPS Sleep and Online Deep Sleep it is.
//
// Which commands a model implements is answered by Model.Supports and
// Model.Commands; the catalog entry of a command is Info.
type Command string

// String returns the command keyword.
func (c Command) String() string { return string(c) }

// CommandGroup is the section of the Teltonika wiki a command is listed in.
type CommandGroup string

// Command sections.
const (
	// GroupCommon is the "Common" section.
	GroupCommon CommandGroup = "common"
	// GroupBluetooth is the "Bluetooth" section.
	GroupBluetooth CommandGroup = "bluetooth"
	// GroupFeatures is the "Features" section.
	GroupFeatures CommandGroup = "features"
	// GroupOBD is the "OBD" section.
	GroupOBD CommandGroup = "obd"
	// GroupCAN is the CAN adapter section (LV-CAN200, ALL-CAN300).
	GroupCAN CommandGroup = "can"
)

// Commands of the common section, shared by the FMB family and FMC640 unless
// the comment says otherwise.
const (
	// CmdGetInfo returns the device information (time, GPS, storage, ...).
	CmdGetInfo Command = "getinfo"
	// CmdGetVer returns firmware, hardware and IMEI; see ParseGetVer.
	CmdGetVer Command = "getver"
	// CmdGetStatus returns the modem and network status.
	CmdGetStatus Command = "getstatus"
	// CmdGetGPS returns the current GPS position data.
	CmdGetGPS Command = "getgps"
	// CmdGetIO returns the current IO element values.
	CmdGetIO Command = "getio"
	// CmdGGPS returns the position as a Google Maps link (FMB family only).
	CmdGGPS Command = "ggps"
	// CmdReadIO reads one IO element: "readio <avlID>".
	CmdReadIO Command = "readio"
	// CmdCPUReset restarts the device. The device sends no response.
	CmdCPUReset Command = "cpureset"
	// CmdFWStats returns the firmware update statistics (FMB family only).
	CmdFWStats Command = "fwstats"
	// CmdGetRecord forces a record to be sent. The device sends no response.
	CmdGetRecord Command = "getrecord"
	// CmdGetIMEICCID returns the IMEI and the SIM ICCID. FMB family: "getimeiccid
	// <gsmNumber>" with the number in international format; FMC640: no argument.
	CmdGetIMEICCID Command = "getimeiccid"
	// CmdGetIMSI returns the SIM IMSI (FMB family only, firmware 03.10.02 or
	// later).
	CmdGetIMSI Command = "getimsi"
	// CmdGetOps returns the operators visible to the modem (FMB family only).
	CmdGetOps Command = "getops"
	// CmdAllVer returns every version string of the device (FMB family only).
	CmdAllVer Command = "allver"
	// CmdGetParam reads configuration parameters: "getparam <id>[;<id>...]".
	CmdGetParam Command = "getparam"
	// CmdSetParam writes configuration parameters: "setparam <id>:<value>[;...]".
	CmdSetParam Command = "setparam"
	// CmdFlush sets the server and sends the stored records:
	// "flush IMEI,APN,LOGIN,PASS,IP,PORT,MODE".
	CmdFlush Command = "flush"
	// CmdCountRecs returns the number of stored records (FMB family only).
	CmdCountRecs Command = "countrecs"
	// CmdWebConnect makes the device connect to the server now.
	CmdWebConnect Command = "web_connect"
	// CmdDeleteRecords deletes the stored records (FMC640: records on FLASH).
	CmdDeleteRecords Command = "deleterecords"
	// CmdSetDigOut drives the digital outputs. FMB family: "setdigout ## Y1 Y2
	// Z1 Z2"; FMC640: "setdigout XXXX Y1 Y2 Y3 Y4".
	CmdSetDigOut Command = "setdigout"
	// CmdClearDigOutPrio clears the output priorities: "cleardigoutprio ###"
	// (FMB family only).
	CmdClearDigOutPrio Command = "cleardigoutprio"
	// CmdSetIgnDigOut drives the outputs depending on the ignition:
	// "setigndigout ### Y1 Y2 Y3" (FMB family only).
	CmdSetIgnDigOut Command = "setigndigout"
	// CmdBattery returns the battery state (FMB family only).
	CmdBattery Command = "battery"
	// CmdWDLog returns the watchdog log (FMB family only).
	CmdWDLog Command = "wdlog"
	// CmdDefaultCfg restores the default configuration.
	CmdDefaultCfg Command = "defaultcfg"
	// CmdSetKey adds or replaces a key: "setkey <old> <new>" (FMB family only).
	CmdSetKey Command = "setkey"
	// CmdDelKey deletes a key: "delkey <old>" (FMB family only).
	CmdDelKey Command = "delkey"
	// CmdBBRead reads the black box records: "bbread [#]" (FMB family only).
	CmdBBRead Command = "bbread"
	// CmdBBInfo returns the black box information: "bbinfo [#]" (FMB family
	// only).
	CmdBBInfo Command = "bbinfo"
	// CmdSDFormat formats the SD card (FMB family only).
	CmdSDFormat Command = "sdformat"
)

// Common commands that only FMC640 implements.
const (
	// CmdGetCfgTime returns the configuration time (FMC640 only).
	CmdGetCfgTime Command = "getcfgtime"
	// CmdGetNMEAInfo returns the NMEA information (FMC640 only).
	CmdGetNMEAInfo Command = "getnmeainfo"
	// CmdCANInfo returns the CAN bus information (FMC640 only).
	CmdCANInfo Command = "can_info"
	// CmdTachoCheck checks the tachograph connection (FMC640 only).
	CmdTachoCheck Command = "tachocheck"
	// CmdTachoConnect connects to the tachograph (FMC640 only).
	CmdTachoConnect Command = "tacho_connect"
	// CmdBanList returns the ban list (FMC640 only).
	CmdBanList Command = "banlist"
	// CmdCrashLog returns the crash log (FMC640 only).
	CmdCrashLog Command = "crashlog"
	// CmdDeleteAllSMS deletes every SMS stored on the SIM (FMC640 only).
	CmdDeleteAllSMS Command = "delete_all_sms"
	// CmdBRAMInfo returns the battery-backed RAM information (FMC640 only).
	CmdBRAMInfo Command = "braminfo"
	// CmdGetGNSS returns the GNSS information (FMC640 only).
	CmdGetGNSS Command = "getgnss"
	// CmdResetLimits resets the limits (FMC640 only).
	CmdResetLimits Command = "resetlimits"
	// CmdGetLimits returns the limits (FMC640 only).
	CmdGetLimits Command = "getlimits"
	// CmdScanFMS scans the FMS interface (FMC640 only).
	CmdScanFMS Command = "scanfms"
	// CmdScanEVFMS scans the EV FMS interface (FMC640 only).
	CmdScanEVFMS Command = "scanevfms"
	// CmdKLineCheck checks the K-Line interface (FMC640 only).
	CmdKLineCheck Command = "klinecheck"
)

// Commands of the Bluetooth section (FMB family only).
const (
	// CmdBTGetList lists the Bluetooth devices: "btgetlist #" with # from 0 to 3.
	CmdBTGetList Command = "btgetlist"
	// CmdBTScan scans for Bluetooth devices.
	CmdBTScan Command = "btscan"
	// CmdBTVisible makes the device visible: "btvisible #" for 1 to 255 seconds.
	CmdBTVisible Command = "btvisible"
	// CmdBTRelease releases the Bluetooth connection: "btrelease [#]" with an
	// optional 1 to 255 seconds.
	CmdBTRelease Command = "btrelease"
	// CmdBTUnpair removes a pairing: "btunpair all" or "btunpair <MAC>".
	CmdBTUnpair Command = "btunpair"
)

// Commands of the features section.
const (
	// CmdFCReset resets the fuel counters (FMB family only).
	CmdFCReset Command = "fc_reset"
	// CmdTowingReact reacts to a towing event (FMB family only).
	CmdTowingReact Command = "towingreact"
	// CmdAutoCalibrateGet returns the auto calibration data (FMB family only).
	CmdAutoCalibrateGet Command = "auto_calibrate:get"
	// CmdOdoSet sets the odometer: "odoset:#". FMC640 takes meters, the FMB
	// family kilometers.
	CmdOdoSet Command = "odoset"
	// CmdOdoGet returns the odometer.
	CmdOdoGet Command = "odoget"
	// CmdGo2Sleep puts the device to sleep (FMB family, firmware
	// 03.27.10.Rev.482 or later; the wiki lists it for FMB965 and FMB930 only).
	CmdGo2Sleep Command = "go2sleep"
	// CmdOnDemandTracking controls on-demand tracking: "on_demand_trackingX"
	// with X 0 (stop), 1 (start) or 2 (one high priority record and send it).
	// Firmware 03.25.06 or later.
	CmdOnDemandTracking Command = "on_demand_tracking"
	// CmdODInfo returns the odometer information (FMC640 only).
	CmdODInfo Command = "odinfo"
)

// Commands of the OBD section (FMB family only). CmdOBDInfo, CmdOEMOBDInfo,
// CmdFaultCodes, CmdClearDTC and CmdGetVIN need an OBD tracker or a Bluetooth
// OBD dongle.
const (
	// CmdOBDInfo returns the OBD information.
	CmdOBDInfo Command = "obdinfo"
	// CmdOEMOBDInfo returns the OEM OBD information.
	CmdOEMOBDInfo Command = "oemobdinfo"
	// CmdFaultCodes returns the OBD fault codes.
	CmdFaultCodes Command = "faultcodes"
	// CmdClearDTC clears the OBD fault codes.
	CmdClearDTC Command = "cleardtc"
	// CmdOEMReset resets the OEM data (the wiki lists it for FMB001, FMB003,
	// FMC003, FMM003 and FMM00A only).
	CmdOEMReset Command = "oemreset"
	// CmdGetVIN returns the vehicle identification number.
	CmdGetVIN Command = "getvin"
	// CmdOBDOEMDataSourceGet reads an OEM data source: "obdoemdatasource:get:<DID>".
	CmdOBDOEMDataSourceGet Command = "obdoemdatasource:get"
	// CmdOBDOEMDataSourceSet sets an OEM data source:
	// "obdoemdatasource:set:<DID>:<source>".
	CmdOBDOEMDataSourceSet Command = "obdoemdatasource:set"
)

// Commands of the CAN adapter section (LV-CAN200, ALL-CAN300). FMC640 only
// implements the first five; the FMB family implements all of them except on
// the models Model.Supports lists.
const (
	// CmdLVCANSetProg selects the CAN program: "lvcansetprog #". FMB family 3 to
	// 5 digits, FMC640 three digits.
	CmdLVCANSetProg Command = "lvcansetprog"
	// CmdLVCANGetProg returns the selected CAN program.
	CmdLVCANGetProg Command = "lvcangetprog"
	// CmdLVCANGetInfo returns the CAN adapter information.
	CmdLVCANGetInfo Command = "lvcangetinfo"
	// CmdLVCANSimpleTacho enables the simple tachograph: "lvcansimpletacho 0|1".
	// FMC640 sends no response.
	CmdLVCANSimpleTacho Command = "lvcansimpletacho"
	// CmdLVCANClear clears a counter: "lvcanclear 0|1|2".
	CmdLVCANClear Command = "lvcanclear"
	// CmdLVCANFaultCodes returns the CAN fault codes (FMB family only).
	CmdLVCANFaultCodes Command = "lvcanfaultcodes"
	// CmdLVCANOpenAllDoors opens every door (FMB family only).
	CmdLVCANOpenAllDoors Command = "lvcanopenalldoors"
	// CmdLVCANCloseAllDoors closes every door (FMB family only).
	CmdLVCANCloseAllDoors Command = "lvcanclosealldoors"
	// CmdLVCANOpenTrunk opens the trunk (FMB family only).
	CmdLVCANOpenTrunk Command = "lvcanopentrunk"
	// CmdLVCANBlockEngine blocks the engine (FMB family only).
	CmdLVCANBlockEngine Command = "lvcanblockengine"
	// CmdLVCANUnblockEngine unblocks the engine (FMB family only).
	CmdLVCANUnblockEngine Command = "lvcanunblockengine"
	// CmdLVCANTurningLights flashes the turning lights (FMB family only).
	CmdLVCANTurningLights Command = "lvcanturninglights"
	// CmdLVCANHorn sounds the horn (FMB family only).
	CmdLVCANHorn Command = "lvcanhorn"
	// CmdLVCANSetting reads or sets a counter: "lvcansetting:#,#" (FMB140 only,
	// firmware 03.25.15.Rev.145 or later).
	CmdLVCANSetting Command = "lvcansetting"
	// CmdLVCANRefresh refreshes the CAN data (FMB140 only, firmware
	// 03.25.16.Rev.281 or later).
	CmdLVCANRefresh Command = "lvcanrefresh"
	// CmdLVCANReset resets the CAN adapter (FMB140 only, firmware
	// 03.25.16.Rev.281 or later).
	CmdLVCANReset Command = "lvcanreset"
	// CmdLVCANCheck checks the CAN adapter (FMB140 only, firmware
	// 03.25.16.Rev.281 or later).
	CmdLVCANCheck Command = "lvcancheck"
	// CmdLVCANDTCClear clears the CAN fault codes (FMB family, firmware
	// 03.30.01.Rev.05 or later).
	CmdLVCANDTCClear Command = "lvcandtcclear"
)
