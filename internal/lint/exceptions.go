package lint

// exceptions are the places that break a rule today, by file#Symbol or a file alone; the lists only shrink.
var exceptions = map[string][]string{
	// The trial of a command is the run of deck.command_try, which the gateway decided.
	"handler": {"internal/app/project/drafts.go#Service.commandTry"},
	"exec": {
		"internal/app/updates/updates.go", "internal/provider/codex/gen/main.go", "internal/script/runtime.go",
	},
	"read": {
		"internal/app/feed/push.go#Service.vapidKeys", "internal/app/files/files.go#Service.OpenFile",
		"internal/app/files/light.go#Service.Thumb", "internal/app/files/resource.go#Service.fileRead",
		"internal/app/files/thumbs.go#Service.OpenDataThumb", "internal/app/models/option_files.go#Service.withFiles",
		"internal/app/modules/module_data.go#Service.RestoreUpload",
		"internal/app/modules/module_zip.go#Service.ReadUpload", "internal/app/snapshots/snapshot.go#BeforeUpdate",
		"internal/app/updates/updates.go#sameFile", "internal/app/updates/updates.go#syncDir",
		"internal/auth/codes.go#Auth.find", "internal/auth/origins.go#ReadOrigins", "internal/files/files.go#Ref.Open",
		"internal/node/allow.go#ReadAllowed", "internal/node/join.go#Load", "internal/node/join.go#Move",
		"internal/process/input.go#copyFile", "internal/process/log.go#Runner.Tail",
		"internal/provider/codex/codex.go#Adapter.Terminal", "internal/provider/codex/codex.go#Adapter.box",
		"internal/provider/codex/gen/main.go#load", "internal/provider/program.go#ReadSession",
		"internal/release/release.go#ReadPending", "internal/sandbox/bwrap_linux.go#Sandbox.check",
		"internal/sandbox/path.go#WSL", "internal/sandbox/path.go#nvm", "internal/sandbox/path.go#shell",
		"internal/tools/browser.go#Browser.Load",
	},
	"write": {
		"cmd/deck/main.go#main", "cmd/deck/main.go#pending", "internal/app/snapshots/snapshot.go#archive",
		"internal/app/updates/updates.go#Service.update", "internal/process/settle.go#Runner.kept",
		"internal/provider/codex/gen/main.go#main", "internal/provider/shellcheck.go#ShellCheck.Check",
	},
	// The asset name of a release names the OS of the build.
	"goos": {"internal/release/release.go#Variant"},
	// The Look picks its buttons by command until it is deck's screen.
	"pick": {"web/src/settings/Appearance.tsx"},
	"env": {
		"internal/provider/codex/config.go#codexHome", "internal/sandbox/env.go#environ",
		"internal/sandbox/refused.go#hidden",
	},
	"dropped": {
		"internal/app/asks/consent.go#Service.Consent", "internal/app/asks/consent.go#Service.shown",
		"internal/app/asks/heard.go#Service.Heard", "internal/app/asks/heard.go#Service.tell",
		"internal/app/feed/push.go#Service.PushNew", "internal/app/feed/push.go#Service.deliver",
		"internal/app/files/files.go#Service.Upload", "internal/app/files/outbox.go#Service.Drain",
		"internal/app/models/option_files.go#Service.KeepBig", "internal/app/models/spend.go#Service.answered",
		"internal/app/models/transcribe.go#Service.recordingTranscribe",
		"internal/app/processes/failures.go#Service.ScreenDrawn",
		"internal/app/providers/agents.go#Service.agentRow", "internal/app/providers/agents.go#Service.discover",
		"internal/app/providers/limit.go#Service.Answered", "internal/app/providers/limit.go#Service.Limited",
		"internal/app/providers/limit.go#Service.lift", "internal/app/providers/limit.go#Service.sweepPauses",
		"internal/app/providers/selfcheck.go#Service.Checks", "internal/app/providers/selfcheck.go#Service.clearCheck",
		"internal/auth/auth.go#Auth.Session", "internal/gateway/approve.go#Gateway.delivered",
		"internal/gateway/approve.go#Gateway.taken", "internal/gateway/gate.go#Gateway.Decide",
		"internal/gateway/press.go#Gateway.giveBack", "internal/process/files.go#Runner.dropFiles",
		"internal/process/health.go#Runner.providerHealth", "internal/process/log.go#Runner.event",
		"internal/process/resume.go#Runner.loginPast", "internal/process/resume.go#Runner.setGroup",
		"internal/process/script.go#Runner.warnOf", "internal/process/submit.go#Runner.keepSubmitted",
		"internal/process/wake.go#Runner.reached", "internal/process/wake.go#Runner.unclaim",
		"internal/process/wake.go#Runner.wake",
	},
	"failure": {
		"internal/app/modules/module_data.go#Service.projectReset", "internal/app/owners/devices.go#errNoDevice",
		"internal/app/project/import.go#Service.projectImport",
		"internal/app/project/project_delete.go#Service.projectDelete",
		"internal/app/signins/agent_login.go#Service.agentLogin", "internal/auth/auth.go#ErrSignIn",
		"internal/auth/browser.go#ErrUnknown", "internal/auth/codes.go#WriteCode", "internal/auth/passkey.go#relying",
		"internal/egress/node.go#NodeConn", "internal/egress/node.go#dialLoopback", "internal/files/files.go#Save",
		"internal/files/light.go#Thumb", "internal/modelproxy/hops.go#queued",
		"internal/node/hub.go#Hub.Probe",
	},
	// The files of the client not yet on the theme's scales; each box that moves one takes it out.
	"sized": {
		"web/src/app/Backdrop.module.css", "web/src/app/ChatPanel.tsx",
		"web/src/app/Island.tsx",
		"web/src/app/NavStatus.tsx", "web/src/app/Places.tsx", "web/src/app/SignIn.tsx", "web/src/app/TodayPanel.tsx", "web/src/app/island.module.css", "web/src/apps/Apps.tsx", "web/src/apps/apps.module.css",
		"web/src/blocks/Block.tsx", "web/src/blocks/blocks.module.css", "web/src/blocks/list.module.css",
		"web/src/blocks/list.tsx", "web/src/chat/Chat.tsx", "web/src/chat/Composer.tsx", "web/src/chat/Feed.tsx",
		"web/src/chat/Message.tsx", "web/src/chat/Shown.tsx", "web/src/chat/TopicBar.tsx", "web/src/chat/Turn.tsx",
		"web/src/chat/WorkStrip.tsx", "web/src/chat/chat.module.css", "web/src/motion/motion.css",
		"web/src/protocol/containers.tsx", "web/src/settings/Appearance.tsx", "web/src/settings/Pushes.tsx",
	},
}

// sameWords are phrases of deck's dictionary one translation rightly says alike, in sorted order.
var sameWords = [][]string{
	{"Address", "url"},
	{"Module", "project", "project_title"},
	{"State", "word"},
	{"Work", "role"},
	{"done", "ready"},
	{"enabled", "on"},
	{"missing", "not installed"},
}
