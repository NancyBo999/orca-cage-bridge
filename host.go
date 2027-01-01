package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Only a local native Orca chat can enable the Mac half of the adapter.
// The CLI path used to execute commands is constant, never taken from env.
func localTeam(home, dir string, get func(string) string) *team {
	id, profile := get("ORCA_AGENT_SESSION_ID"), get("ORCA_USER_DATA_PATH")
	cli := get("ORCA_CLI_COMMAND")
	if !sessionID.MatchString(id) || get("ORCA_STRUCTURED_SESSION") != "1" || get("ORCA_AGENT_SESSION_SPAWN_TOKEN") == "" ||
		!filepath.IsAbs(profile) || filepath.Clean(profile) != profile || profile == "/" ||
		(cli != orcaCLI && cli != filepath.Join(profile, "cli/bin/orca")) ||
		get("ORCA_BOT_TOOLS_TOKEN") != "" || get("ORCA_REMOTE_PAIRING") != "" || get("ORCA_PAIRING_CODE") != "" ||
		(get("ORCA_ENVIRONMENT") != "" && get("ORCA_ENVIRONMENT") != "local") {
		return nil
	}
	root, ok := realDir(dir)
	if !ok {
		return nil
	}
	return &team{id: id, dir: root, profile: profile, scratch: get("ORCA_CHAT_SCRATCH_DIR"), call: hostCall(home, root, orcaCLI, get), confirm: confirmDispatch}
}

var errHost = errors.New("本机 Orca 没有返回可验证的操作结果")

func hostCall(home, dir, path string, get func(string) string) func(context.Context, string, ...string) (json.RawMessage, error) {
	env := []string{"HOME=" + home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8", "SHELL=/bin/zsh", "ORCA_CLI_COMMAND=" + orcaCLI}
	for _, key := range []string{"ORCA_STRUCTURED_SESSION", "ORCA_AGENT_SESSION_ID", "ORCA_AGENT_SESSION_SPAWN_TOKEN", "ORCA_USER_DATA_PATH"} {
		env = append(env, key+"="+get(key))
	}
	return func(ctx context.Context, stdin string, args ...string) (json.RawMessage, error) {
		timeout := 22 * time.Second
		if len(args) > 1 && args[0] == "agent" && args[1] == "wait" {
			timeout = 190 * time.Second
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, append(args, "--environment", "local", "--json")...)
		cmd.Dir = dir
		cmd.Env = env
		cmd.WaitDelay = time.Second
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		raw, err := cmd.Output()
		var resp struct {
			OK     bool
			Result json.RawMessage
		}
		if err != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &resp) != nil || !resp.OK || len(resp.Result) == 0 || string(resp.Result) == "null" {
			return nil, errHost
		}
		return resp.Result, nil
	}
}

// Fixed AppKit UI. No shell, no interpolation of task text into program
// source, no remembered decisions. Cancel is the default key and the only
// outcome of timeout, headless execution, launch failure or malformed output.
const confirmScript = `ObjC.import('AppKit')
ObjC.import('Foundation')
function run(){
  const data=$.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const params=JSON.parse(ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data,$.NSUTF8StringEncoding)))
  const app=$.NSApplication.sharedApplication
  app.setActivationPolicy($.NSApplicationActivationPolicyAccessory)
  const alert=$.NSAlert.alloc.init
  alert.messageText='允许 Claude 请 '+params.Target+' 处理一次任务？'
  alert.informativeText='Orca 将在下方工作区新建聊天，发送框内任务并把回复交回 Claude。目标智能体沿用它在 Mac 上的工具和权限，可能访问项目、修改文件并使用额度。请勿发送密钥。'
  if (params.Incoming) {
    alert.messageText='允许 '+params.Target+' 把这次任务交给 Claude？'
    const scope=params.Limited?'当前为纯聊天，Claude 没有项目文件工具。':'Claude 可按 Cage 授权操作项目文件。'
    alert.informativeText='确认后才把任务交给 Cage 内的 Claude，可能消耗额度。'+scope+'结论可回到原发起方。“拒绝并回报”会通知发起方，可能将它唤醒。取消不回报，原任务可能仍待处理。'
  }
  const view=$.NSScrollView.alloc.initWithFrame($.NSMakeRect(0,0,520,232))
  view.hasVerticalScroller=true
  view.borderType=$.NSBezelBorder
  const text=$.NSTextView.alloc.initWithFrame($.NSMakeRect(0,0,492,232))
  text.editable=false
  text.selectable=true
  text.richText=false
  text.font=$.NSFont.systemFontOfSize(14)
  text.textContainerInset=$.NSMakeSize(9,10)
  text.verticallyResizable=true
  text.autoresizingMask=$.NSViewWidthSizable
  text.string='工作区\n'+params.Directory+'\n\n将要发送的完整任务\n'+params.Task
  view.documentView=text
  alert.accessoryView=view
  alert.addButtonWithTitle('取消')
  alert.addButtonWithTitle('仅允许这一次')
  if (params.Incoming) alert.addButtonWithTitle('拒绝并回报')
  app.activateIgnoringOtherApps(true)
  // macOS JXA may bridge an NSInteger as a decimal string.
  const code=String(alert.runModal)
  return code==='1001'?'send-once':params.Incoming&&code==='1002'?'reject-and-report':'cancel'
}`

func confirmDispatch(ctx context.Context, a approval) decision {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	data, err := json.Marshal(a)
	if err != nil {
		return cancelTask
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", confirmScript)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
	cmd.Stdin = strings.NewReader(string(data))
	cmd.WaitDelay = time.Second
	result, err := cmd.Output()
	if err == nil && ctx.Err() == nil {
		if string(result) == "send-once\n" {
			return permitOnce
		}
		if a.Incoming && string(result) == "reject-and-report\n" {
			return declineWithNotice
		}
	}
	return cancelTask
}
