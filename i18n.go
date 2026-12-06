package main

import "fmt"

// UI strings live here, one {zh, en} pair per key (D 2026-12-06 round
// 7: the language selector must really switch every label). tr() reads
// the pair for the active language; a missing English entry falls back
// to Chinese, and a missing key falls back to the key itself.
//
// langEn is refreshed from the persisted 语言 setting once per frame by
// applyDerived, before any label is built.

var langEn bool

var uiStrings = map[string][2]string{
	// Dashboard: host blocks.
	"sampling":   {"采样中…", "Sampling…"},
	"waiting":    {"等待数据…", "Waiting for data…"},
	"local":      {"本机", "Local"},
	"remote":     {"远程", "Remote"},
	"offline":    {"离线", "Offline"},
	"offlinePfx": {"离线: ", "Offline: "},
	"errorPfx":   {"错误: ", "Error: "},
	"gpuMem":     {"GPU 内存", "GPU Memory"},
	"memory":     {"内存", "Memory"},

	// Tabs and table headers.
	"tabGpuProcs": {"GPU 进程 (%d)", "GPU Processes (%d)"},
	"tabAllProcs": {"全部进程", "All Processes"},
	"tabPorts":    {"端口", "Ports"},
	"colProc":     {"进程", "Process"},
	"colPid":      {"PID", "PID"},
	"colMem":      {"内存", "Mem"},
	"colSm":       {"SM", "SM"},
	"colCpu":      {"CPU", "CPU"},
	"colPort":     {"端口", "Port"},
	"colAddr":     {"地址", "Address"},
	"colType":     {"类型", "Type"},
	"total":       {"总计 %d", "Total %d"},
	"noPorts":     {"（无匹配的端口）", "(No matching ports)"},
	"ip":          {"IP", "IP"},

	// Port scopes.
	"scopeLocal": {"本机", "Local"},
	"scopeLan":   {"局域网", "LAN"},
	"scopeAll":   {"全部接口", "All interfaces"},
	"scopeOther": {"其他", "Other"},

	// Settings window.
	"settings":       {"设置", "Settings"},
	"appearance":     {"外观", "Appearance"},
	"darkMode":       {"深色模式", "Dark mode"},
	"on":             {"已开启", "On"},
	"off":            {"已关闭", "Off"},
	"language":       {"语言", "Language"},
	"winOpacity":     {"窗口背景透明度", "Window background opacity"},
	"bgOpacity":      {"背景不透明度", "Background opacity"},
	"contentOpa":     {"内容不透明度", "Content opacity"},
	"bgColor":        {"背景颜色", "Background color"},
	"accent":         {"强调色", "Accent color"},
	"fontSize":       {"字体大小", "Font size"},
	"bgImage":        {"背景图片", "Background image"},
	"browse":         {"浏览...", "Browse..."},
	"clear":          {"清除", "Clear"},
	"imageMode":      {"图片模式", "Image mode"},
	"imageScale":     {"图片缩放", "Image scale"},
	"imageOpacity":   {"图片不透明度", "Image opacity"},
	"dragHint":       {"提示：可将图片拖放到窗口上", "Tip: you can drop an image onto the window"},
	"behavior":       {"行为", "Behavior"},
	"alwaysOnTop":    {"窗口置顶", "Always on top"},
	"lockPos":        {"锁定位置", "Lock position"},
	"showHistory":    {"显示历史曲线", "Show history graphs"},
	"refreshInterval": {"刷新间隔 (毫秒)", "Refresh interval (ms)"},
	"remoteHosts":    {"远程主机", "Remote hosts"},
	"disable":        {"停用", "Disable"},
	"enable":         {"启用", "Enable"},
	"add":            {"添加", "Add"},
	"remotePh":       {"user@host 或 ~/.ssh/config 主机名", "user@host or a ~/.ssh/config host"},
	"remoteHelp": {"~/.ssh/config 中的主机名或 user@host。需要密钥登录（无密码提示）、Linux 和 bash；远程侧需 ~/bin/hud 与 libhudcore.so（--sample-once）。" +
		"GPU 数据需要 nvidia-smi。",
		"A host from ~/.ssh/config or user@host. Needs key-based login (no password " +
			"prompt), Linux and bash; the remote side needs ~/bin/hud and libhudcore.so " +
			"(--sample-once). GPU data needs nvidia-smi."},
	"portCats":     {"端口分类", "Port categories"},
	"catLLM":       {"LLM", "LLM"},
	"catWeb":       {"网页", "Web"},
	"catProxy":     {"代理", "Proxy"},
	"catService":   {"服务", "Service"},
	"catOther":     {"其他", "Other"},
	"portLLM":      {"LLM", "LLM"},
	"portWeb":      {"网页", "Web"},
	"portProxy":    {"代理", "Proxy"},
	"portRangeHint": {"逗号分隔的端口或范围: 80,443,8000-8099", "Comma-separated ports or ranges: 80,443,8000-8099"},
	"resetDefaults": {"恢复默认", "Reset defaults"},
	"quit":          {"退出", "Close"},

	// Image modes.
	"modeTile": {"平铺", "Tile"},
	"modeFill": {"填充", "Fill"},
	"modeFit":  {"适应", "Fit"},
	"modeCenter": {"居中", "Center"},

	// File browser.
	"chooseBg":   {"选择背景图片", "Choose background image"},
	"fbEmpty":    {"（此目录没有子目录或图片）", "(No subfolders or images here)"},
	"copyAll":    {"复制全部", "Copy all"},
}

// tr returns the label for key in the active language, falling back to
// the Chinese entry and then to the key itself.
func tr(key string) string {
	v, ok := uiStrings[key]
	if !ok {
		return key
	}
	if langEn && v[1] != "" {
		return v[1]
	}
	return v[0]
}

// trf is tr for templates with % verbs; args fill them.
func trf(key string, args ...any) string {
	return fmt.Sprintf(tr(key), args...)
}