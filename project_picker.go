package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

type projectDialog struct {
	Paths         []string
	Current, Task string
	Chat          string
}

type projectChooser func(context.Context, projectDialog) int

// Present only real, currently authorized directories. The UI never supplies
// a filesystem path. Its result is an index into this private snapshot.
func projectList(s snapshot) []string {
	paths := []string{}
	for _, group := range s.Groups {
		if !slices.Contains(s.Projects, group.Workspace) {
			continue
		}
		for _, p := range group.Folders {
			if real, err := s.fileDirectory(p); err == nil && real == p && safeTask(p) && !strings.Contains(p, "\n") {
				paths = append(paths, p)
			}
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

type projectScope struct {
	dir    string
	info   os.FileInfo
	origin string
	linked string // nonempty only for a linked checkout with host-only Git
}

func (s projectScope) valid() bool {
	info, err := os.Lstat(s.dir)
	if err != nil || !info.IsDir() || s.info == nil || !os.SameFile(s.info, info) {
		return false
	}
	if s.linked != "" {
		common, ok := linkedMetadata(s.dir)
		return ok && common == s.linked
	}
	return true
}

var errPickCancelled = errors.New("已取消选择，原项目保持不变。本次任务未发送。")
var errPickChanged = errors.New("项目、共享或本机聊天发生变化。本次任务未发送，请重新选项目。")

// Tabs are normal indentation in pasted code and cannot hide or reorder text.
// Other controls, bidi and zero-width characters still fail this check.
func previewTask(task string) bool {
	return visibleText(strings.ReplaceAll(task, "\t", " "), 32000)
}

func (b bridge) chooseProject(ctx context.Context, current, task string) (projectScope, error) {
	if task != "" && !previewTask(task) {
		return projectScope{}, errors.New("任务超过 32000 字或含不可预览的控制字符，未发送。请单独发送「选项目」，选定后再发任务。")
	}
	if b.choose == nil || b.team == nil || b.team.call == nil {
		return projectScope{}, errors.New("无法打开项目选择框，本次任务未发送。请在本机 Orca 的 Claude 聊天中重试。")
	}
	who, title, ok := b.team.chatOrigin(ctx)
	if !ok {
		return projectScope{}, errPickChanged
	}
	s, err := b.status(ctx)
	if err != nil {
		return projectScope{}, errPickChanged
	}
	paths := projectList(s)
	if len(paths) == 0 {
		return projectScope{}, errors.New("没有可用的 Cage 共享项目。本次任务未发送。")
	}
	choices := make([]projectScope, len(paths))
	for i, p := range paths {
		st, _ := os.Lstat(p)
		choices[i] = projectScope{dir: p, info: st, origin: who}
	}
	if ctx.Err() != nil {
		return projectScope{}, errPickCancelled
	}
	// A global status-bar click can race with a tab switch. Identify the
	// receiving chat in the confirmation itself, even for duplicate titles.
	if !visibleText(title, 80) || strings.Contains(title, "\n") {
		title = "Claude"
	}
	label := strings.TrimSpace(title) + " · " + b.team.id[len(b.team.id)-6:]
	index := b.choose(ctx, projectDialog{Paths: paths, Current: current, Task: task, Chat: label})
	if ctx.Err() != nil || index < 0 || index >= len(choices) {
		return projectScope{}, errPickCancelled
	}
	chosen := choices[index]
	if err := b.confirmScope(ctx, chosen); err != nil {
		return projectScope{}, errPickChanged
	}
	return chosen, nil
}

func (b bridge) confirmScope(ctx context.Context, scope projectScope) error {
	if !scope.valid() {
		return errPickChanged
	}
	who, ok := b.team.origin(ctx)
	if !ok || who != scope.origin {
		return errPickChanged
	}
	s, err := b.status(ctx)
	if err != nil || !slices.Contains(projectList(s), scope.dir) {
		return errPickChanged
	}
	b.dir = scope.dir
	b.fileView = true
	dir, err := b.verify(ctx, s, false)
	if err != nil || dir != scope.dir || !scope.valid() || ctx.Err() != nil {
		return errPickChanged
	}
	return nil
}

// Fixed script, JSON via stdin only. No interpolation into executable code.
const projectScript = `ObjC.import('AppKit')
ObjC.import('Foundation')
function run(){
  const data=$.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const params=JSON.parse(ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data,$.NSUTF8StringEncoding)))
  const app=$.NSApplication.sharedApplication
  app.setActivationPolicy($.NSApplicationActivationPolicyAccessory)
  const alert=$.NSAlert.alloc.init
  alert.messageText='选择 Claude 要编辑的项目'
  alert.informativeText='聊天：'+params.Chat+'\n当前：'+(params.Current||'纯聊天')+
    '\n\nClaude 可在此聊天读取、搜索和编辑所选项目。不会新增共享或切换 Orca 工作区。断开后需重新选择。'+
    (params.Task?'\n选定后将发送下方任务。':'\n选定后再发送任务，本次不调用模型。')
  const height=params.Task?220:46
  const view=$.NSView.alloc.initWithFrame($.NSMakeRect(0,0,574,height))
  const menu=$.NSPopUpButton.alloc.initWithFramePullsDown($.NSMakeRect(0,height-36,574,32),false)
  menu.addItemWithTitle('请选择已共享的目录…')
  for (let i=0;i<params.Paths.length;i++) {
    const p=params.Paths[i]
    menu.addItemWithTitle(p.slice(p.lastIndexOf('/')+1)+'    —    '+p)
    menu.itemAtIndex(i+1).toolTip=p
  }
  menu.selectItemAtIndex(0)
  view.addSubview(menu)
  if(params.Task){
    const scroll=$.NSScrollView.alloc.initWithFrame($.NSMakeRect(0,0,574,170))
    scroll.hasVerticalScroller=true
    scroll.borderType=$.NSBezelBorder
    const text=$.NSTextView.alloc.initWithFrame($.NSMakeRect(0,0,550,166))
    text.editable=false
    text.selectable=true
    text.richText=false
    text.textContainerInset=$.NSMakeSize(9,10)
    text.font=$.NSFont.systemFontOfSize(14)
    text.verticallyResizable=true
    text.autoresizingMask=$.NSViewWidthSizable
    text.string=params.Task
    scroll.documentView=text
    view.addSubview(scroll)
  }
  alert.accessoryView=view
  alert.addButtonWithTitle('取消')
  alert.addButtonWithTitle(params.Task?'选择并发送':'使用此项目')
  app.activateIgnoringOtherApps(true)
  const button=String(alert.runModal)
  const i=Number(menu.indexOfSelectedItem)
  return button==='1001' && i>0 && i<=params.Paths.length ? 'project:'+String(i-1) : 'cancel'
}`

func projectChoice(answer string, count int) int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(answer, "project:"), "\n"))
	if err != nil || n < 0 || n >= count || answer != "project:"+strconv.Itoa(n)+"\n" {
		return -1
	}
	return n
}

func showProjectDialog(ctx context.Context, p projectDialog) int {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	raw, err := json.Marshal(p)
	if err != nil {
		return -1
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", projectScript)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
	cmd.Stdin = strings.NewReader(string(raw))
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil || ctx.Err() != nil {
		return -1
	}
	return projectChoice(string(out), len(p.Paths))
}
