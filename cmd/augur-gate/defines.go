package main

const (
	SHIM_POSITION        = 1
	CONFIG_POSITION      = 1
	CONFIG_ENV           = "AUGUR_GATE_CONFIG"
	ORIGINAL_COMMAND_ENV = "SSH_ORIGINAL_COMMAND"
	NO_CONFIG            = "augur-gate: no config: pass its path or set AUGUR_GATE_CONFIG"
	NO_LOGIN             = "augur-gate: no command: interactive logins are refused"
)
