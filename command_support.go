package teltonika

// Supports reports whether a device of this model implements cmd, according to
// the command pages of the Teltonika wiki (the FMB130, FMC150 and FMM001 pages
// render the FMB family set, filtered by the hardware list of each command):
//
//   - ModelFMC640 implements the FMC640 set (40 commands).
//   - ModelFMB130, ModelFMC125 and ModelFMC130 implement the FMB family set (69)
//     minus go2sleep, oemreset, lvcansetting, lvcanrefresh, lvcanreset and
//     lvcancheck (63 commands).
//   - ModelFMC150 implements the FMB family set minus setdigout,
//     cleardigoutprio, setigndigout, battery, the 18 CAN adapter commands,
//     go2sleep and oemreset (45 commands).
//   - ModelFMM001 implements the FMB family set minus setdigout,
//     cleardigoutprio, setigndigout, the 18 CAN adapter commands, go2sleep and
//     oemreset (46 commands).
//   - ModelFMB920 and ModelFMC920 implement the FMB family set minus the 18 CAN
//     adapter commands, go2sleep and oemreset (49 commands).
//   - Any other model, ModelGeneric and ModelAuto included, is treated as
//     unknown: every one of the 85 commands is allowed, because there is no way
//     to tell what the device implements. Where the syntax differs between the
//     families, the FMB family syntax applies.
//
// The wiki also restricts some commands to hardware or firmware versions
// (see the Cmd constants); those restrictions are documentation only and are
// not enforced. Supports reports false for a command that is not in the catalog.
func (m Model) Supports(cmd Command) bool {
	info, ok := commandIndex[cmd]
	return ok && supports(m, info)
}

// Commands returns the commands the model supports (see Supports), in catalog
// order. The slice is a new copy on every call.
func (m Model) Commands() []Command {
	out := make([]Command, 0, len(catalog))
	for _, info := range catalog {
		if supports(m, info) {
			out = append(out, info.Command)
		}
	}
	return out
}

// supports applies the per-model rules documented on Model.Supports.
func supports(m Model, info CommandInfo) bool {
	switch m {
	case ModelFMC640:
		return info.fam&famFMC640 != 0
	case ModelFMB130, ModelFMC125, ModelFMC130:
		if info.fam&famFMB == 0 {
			return false
		}
		switch info.Command {
		case CmdGo2Sleep, CmdOEMReset, CmdLVCANSetting, CmdLVCANRefresh, CmdLVCANReset, CmdLVCANCheck:
			return false
		}
		return true
	case ModelFMC150:
		if info.fam&famFMB == 0 || info.Group == GroupCAN {
			return false
		}
		switch info.Command {
		case CmdSetDigOut, CmdClearDigOutPrio, CmdSetIgnDigOut, CmdBattery, CmdGo2Sleep, CmdOEMReset:
			return false
		}
		return true
	case ModelFMM001:
		if info.fam&famFMB == 0 || info.Group == GroupCAN {
			return false
		}
		switch info.Command {
		case CmdSetDigOut, CmdClearDigOutPrio, CmdSetIgnDigOut, CmdGo2Sleep, CmdOEMReset:
			return false
		}
		return true
	case ModelFMB920, ModelFMC920:
		if info.fam&famFMB == 0 || info.Group == GroupCAN {
			return false
		}
		return info.Command != CmdGo2Sleep && info.Command != CmdOEMReset
	default:
		return true
	}
}
