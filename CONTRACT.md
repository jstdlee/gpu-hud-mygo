# GPU HUD (mygo + Rust) — 模块契约

> 两个并行工作包共用本文件。**改本文件前先和对方包对齐。**

## 目录

```
outputs/gpu-hud-mygo/          Go module `hud`（mygo 原生 UI 外壳）
  go.mod                       require github.com/egoist/mygo v0.11.1 + replace => ../../work/mygo-src
  core/hudcore/                Go 绑定包：ffi 加载 libhud.so，把 JSON 解成 Go 结构
  core/hudcore/rust/           Rust crate `hudcore`（cdylib → libhudcore.so）
  core/hudcore/mygo-plugin.json
  *.go                         UI（main.go + ui_*.go）
work/mygo-src/                 egoist/mygo 源码（只读参考，勿改）
work/imgui-baseline/           旧版 ImGui C++ 基线（只读参考 + 加 fps 探针）
work/stitch/                   Stitch 设计稿 HTML/PNG（视觉真相）
```

## Rust → C ABI（libhudcore.so）

```c
const char* hudcore_version(void);                 // "hudcore 0.1.0"
char* hudcore_sample(int want_sys_procs, int want_ports);  // malloc 的 JSON 字符串，Go 用 hudcore_free 释放
void  hudcore_free(char* s);
char* hudcore_parse_remote(const char* nvidia_smi_csv, const char* meminfo, const char* stat,
                           const char* net_tcp, const char* net_udp, const char* ps_out,
                           const char* ip_json);   // 可选（stretch），签名可微调，改前同步
```

- `hudcore_sample` 是**同步、无锁等待**的一次采样；调用节奏由 Go 侧 goroutine 控制（默认 1000 ms）。
- CPU% 需要两次采样的差值：crate 内部用 `Mutex<State>` 保存上一次 `/proc/stat` 与每个 pid 的 jiffies；第一次返回 `cpu_pct: -1`。
- 环境变量 `HUDCORE_DEMO=1`：不读机器，返回合成数据（有随机抖动、进程名、端口），用于无 NVML 的容器里截图。
- 机器上没有 NVML / amdgpu 时 `gpus: []`，不报错；出错写进 `"error"` 字段。
- **所有字段始终输出**（未知用 -1 / null / ""），方便 Go 侧解码。

## Snapshot JSON

```json
{
  "seq": 12,
  "error": null,
  "hostname": "dgx",
  "gpus": [{
    "vendor": "NVIDIA", "name": "NVIDIA GB10",
    "util": 16, "mem_util": -1,
    "mem_used": 516747264, "mem_total": 130842509312, "unified": true,
    "temp_c": 51, "power_w": 12.0, "power_limit_w": -1,
    "clock_mhz": 2177, "mem_clock_mhz": -1, "fan_pct": -1
  }],
  "cpu_util": 33.0,
  "ram_used": 1136266280,  "ram_total": 130842509312,
  "swap_used": 0,          "swap_total": 0,
  "gpu_procs": [{"pid": 2535000, "ppid": 1, "gpu": 0, "name": "tela", "mem_bytes": 12025908428, "sm_util": 1, "cpu_pct": 89.0}],
  "sys_procs": [{"pid": 1, "ppid": 0, "name": "systemd", "cpu_pct": 0.0, "rss": 1234567, "gpu_mem": 0}],
  "socks":    [{"port": 22, "proto": "tcp", "addr": "192.168.8.159", "scope": "lan", "pid": 1234}],
  "addrs":    [{"iface": "enp1s0", "addr": "192.168.8.159", "prefix": 24}]
}
```

- `gpu_procs`：按 `mem_bytes` 降序、再 `sm_util` 降序；统一内存（`unified=true`）下 `mem_used` = 各进程 `mem_bytes` 之和，`mem_total` = 系统 RAM（与旧版 `metrics.cpp` 语义一致）。
- `ppid`（gpu_procs 与 sys_procs 均有，2026-12-06 加法扩展，D 已授权）：父进程 pid，从 `/proc/<pid>/stat` 读取；读不到为 -1。UI 侧按它建进程树。
- `sys_procs`：仅当 `want_sys_procs=1` 时填充；按 `cpu_pct` 降序。
- `socks`：仅当 `want_ports=1` 时填充；`proto` ∈ `tcp|udp`（tcp = LISTEN，udp = 已 bind）；`scope` 由 Rust 判定：`local`（127.0.0.1/::1）、`lan`（私网地址且在物理接口上）、`all`（0.0.0.0/::）、`other`；按端口升序。
- 端口**分类**（LLM/网页/代理/服务/其他）不在 Rust 里做，Go 侧按可配置端口范围判定（设计稿 Settings 里有三组可编辑范围）。

## Go 侧（core/hudcore）

```go
package hudcore

type Snapshot struct { /* 字段与 JSON 一一对应，json tag 对齐 */ }

func Load() error                 // ffi.New("hudcore", manifest).Bind(...)
func Sample(wantSysProcs, wantPorts bool) (*Snapshot, error)
func Version() string
```

- `libhudcore.so` 的查找顺序由 mygo `ffi` 决定：`$MYGO_NATIVE_HUDCORE` → 可执行文件同目录 → `.mygo/native/<goos>-<goarch>/`。
- 容器内构建：`cd core/hudcore/rust && ~/.cargo/bin/cargo build --release`，然后 `cp target/release/libhudcore.so <二进制同目录>` 或设 `MYGO_NATIVE_HUDCORE`。

## UI 范围（以 work/stitch/*.png 为视觉真相）

四屏：① Dashboard（主机块 + GPU 进程表）② Ports ③ Settings 入口态 ④ Settings 面板。
本轮必须：主机块（GPU / GPU 内存(统一) / CPU / 内存 四条 = 标签 + 进度条(内嵌文字) + 右侧迷你走势线）、主机页签（本机；远程主机位留空并显示"未配置"）、三个列表页签（GPU 进程 / 全部进程 / 端口）、端口页的 scope 复选框过滤、Settings 面板的全部字段（先存内存，持久化可后补）、窗口置顶、拖动移动、可折叠。
远程主机（dgx2）= stretch，依赖 `hudcore_parse_remote`。
