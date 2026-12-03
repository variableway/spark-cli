# spark magic — 系统工具

系统级实用工具：DNS 刷新、目录清理、dotfiles 部署、镜像源切换、**toolchain 统一目录（store）**。

## 命令速查

```bash
spark magic flush-dns                         # 刷新 DNS 缓存
spark magic clean [-m node|python]            # 清理 node_modules、package-lock.json 和 .venv
spark magic copy-config [<user@host:path>]    # 部署内置 nvim + ghostty 模板

# 统一 node/pnpm/bun/uv/go/rust 数据目录到一个根
spark magic store set <root>                  # 建布局 + 应用配置 + 写 shell env
spark magic store status                      # 查看当前生效路径
spark magic store env                         # 打印受管 export
spark magic store unset                       # 去掉 shell rc 注入块

# 镜像源切换（pip / go / node 通用子命令）
spark magic <pip|go|node> list
spark magic <pip|go|node> use <name>
spark magic <pip|go|node> current
```

---

## spark magic store

把大体积工具数据统一到指定目录（云盘 / NAS / 大容量盘）。本机保留可执行文件与热缓存。

```bash
spark magic store set /Users/patrick/lazycat_automount/innate/infra
spark magic store set /Volumes/nas/infra --venv      # 另加共享 venv 根
spark magic store set /data/infra --dry-run          # 只预览
spark magic store status
```

| 标志 | 说明 |
|------|------|
| `--venv` | 导出 `UV_PROJECT_ENVIRONMENT=<root>/uv/venvs/default` |
| `--no-rc` | 不修改 shell rc |
| `--skip-tools` | 不调用 pnpm/npm/go，只写目录与 env |
| `--dry-run` | 只打印动作 |

**覆盖工具**：pnpm storeDir、npm cache、bun cache、uv cache/python、Go GOMODCACHE、rustup/cargo registry 软链。

**刻意本地**：`GOCACHE`、`GOTMPDIR`、`~/.cargo/bin`、项目工作区。

详细布局与注意事项见 [features/magic.md](../features/magic.md)。

---

## spark magic flush-dns

```bash
spark magic flush-dns
```

- **macOS**: `sudo dscacheutil -flushcache; sudo killall -HUP mDNSResponder`
- **Windows**: `ipconfig /flushdns`
- **Linux**: `sudo systemctl restart systemd-resolved`

---

## spark magic clean

```bash
spark magic clean                             # 全部
spark magic clean -m node                     # 仅 node
spark magic clean -m python                   # 仅 .venv
```

| 标志 | 说明 |
|------|------|
| `-m, --mode` | `node` / `python`（默认两者） |

扫描 `--path`（默认 `.`），跳过 `.git`。

---

## spark magic copy-config

```bash
spark magic copy-config
spark magic copy-config user@192.168.1.100:~/
spark magic copy-config /mnt/usb/backup/
```

嵌入模板 → `~/.config/{nvim,ghostty}` 或远端；优先 `rsync`。

---

## spark magic pip / go / node

镜像源切换，子命令 `list` / `use <name>` / `current`。

| 命令 | 配置落点 |
|------|----------|
| `spark magic pip` | `~/.pip/pip.conf` |
| `spark magic go` | `go env -w GOPROXY=...` |
| `spark magic node` | `npm config set registry` |

**可用源**（与 features 文档一致）：

- pip: `default` / `tsinghua` / `aliyun` / `douban` / `ustc` / `tencent`
- go: `default` / `aliyun` / `tsinghua` / `goproxy` / `ustc` / `nju`
- node: `default` / `taobao` / `aliyun` / `tencent` / `huawei` / `ustc`

---

## 与 store 的分工

| 问题 | 用哪个 |
|------|--------|
| 依赖/缓存放云盘还是本地？ | `spark magic store` |
| 下载走哪个镜像？ | `spark magic pip\|go\|node` |
