# 系统工具

## 功能概述

`spark magic` 提供日常开发中的系统工具：DNS 缓存刷新、包管理器镜像源切换、目录清理，以及 **toolchain 数据目录统一管理**（node / pnpm / bun / uv / go / rust）。

## 核心能力

### 统一 Toolchain 根目录（store）

把大体积、可重建的工具数据全部指到**同一个根目录**（例如懒猫 NAS / 云盘挂载点），本机只保留可执行文件与小配置。

```bash
# 一条命令：建目录 + 写 env + 改 pnpm/npm/go + 软链 rust + 注入 shell rc
spark magic store set /Users/patrick/lazycat_automount/innate/infra

# 查看当前生效路径
spark magic store status

# 只打印应写入 shell 的 export
spark magic store env

# 去掉 shell rc 里的 spark 注入块（工具配置不会自动还原）
spark magic store unset
```

#### 目录布局（`<root>` 下）

| 子路径 | 工具 | 写入方式 |
|--------|------|----------|
| `pnpm/` | pnpm 全局 store | `pnpm config set store-dir --global` |
| `npm/` | npm cache | `npm config set cache` |
| `bun/` | bun 安装缓存 | `BUN_INSTALL_CACHE_DIR`（env.sh） |
| `uv/cache/` | uv 包缓存 | `UV_CACHE_DIR`（env.sh） |
| `uv/python/` | uv 下载的 CPython | `UV_PYTHON_INSTALL_DIR`（env.sh） |
| `uv/venvs/` | 可选共享 venv 根 | `UV_PROJECT_ENVIRONMENT`（`--venv`） |
| `golang/pkg/mod/` | Go module 缓存 | `go env -w GOMODCACHE=...` |
| `rust/cargo/registry/` | Cargo registry 数据 | 软链 `~/.cargo/registry` |
| `rustup/toolchains/` | rustup 工具链 | 软链 `~/.rustup/toolchains` |
| `env.sh` | 上述 env 的落盘副本 | 由 shell rc `source` |

#### 刻意留在本机的部分

| 路径 | 原因 |
|------|------|
| `GOCACHE` / `GOTMPDIR` | 编译热 I/O，走 SMB 会明显变慢 |
| `~/.cargo/bin` | cargo/rustc 可执行文件，启动要快 |
| 项目源码、`node_modules`、`.next` | 工作区；若要在云盘跑 venv，把**项目目录**放云盘，或使用 `--venv` |

#### 标志（`store set`）

| 标志 | 说明 |
|------|------|
| `--venv` | 额外导出 `UV_PROJECT_ENVIRONMENT=<root>/uv/venvs/default`（多项目共用时慎用） |
| `--no-rc` | 只写 `env.sh`，不改 `~/.zshrc` / `~/.bashrc` |
| `--skip-tools` | 只建目录 + 写 env，不调用 pnpm/npm/go |
| `--dry-run` | 只打印将执行的动作 |

#### 配置落点

- `~/.spark.yaml` → `toolchain_root: <root>`
- `~/.config/spark/toolchain.env` → 受管 export（shell rc 里 source）
- `<root>/env.sh` → 同样内容的副本，便于换机
- shell rc 中的标记块：

```bash
# >>> spark magic store >>>
[ -f '/Users/you/.config/spark/toolchain.env' ] && . '/Users/you/.config/spark/toolchain.env'
# <<< spark magic store <<<
```

#### 推荐工作流（本机开发 + 云盘数据）

```bash
# 1) 指定云盘/挂载根
spark magic store set /Users/patrick/lazycat_automount/innate/infra

# 2) 重开终端
exec zsh

# 3) 核对
spark magic store status

# 4) 正常在本地磁盘开发；依赖缓存/工具链数据已在云盘
pnpm install
uv sync
go build ./...
```

**注意**：

1. **不要**再设 `pnpm_config_store_dir` 环境变量——env 会覆盖 config，把 store 又拉回本地。
2. SMB **不支持硬链接**，pnpm 在云盘 store 上会退化为 copy（安装偏慢，属预期）。
3. NAS 未挂载时，指向云盘的 store / GOMODCACHE 会不可用；`store status` 会提示 root 缺失。
4. pnpm store 与「项目工作区」分离：依赖缓存在云盘，项目仍在本地 `~/innate/...` 即可。

#### 与镜像源命令的关系

| 能力 | 命令 | 作用 |
|------|------|------|
| 数据放哪 | `spark magic store` | **路径**（云盘/本地） |
| 从哪下载 | `spark magic pip/go/node` | **镜像源**（清华/goproxy/npm 淘宝） |

两者独立，可同时使用。

---

### DNS 刷新

```bash
spark magic flush-dns
```

### Python pip 镜像源切换

```bash
spark magic pip list
spark magic pip use tsinghua
spark magic pip current
```

| 名称 | 说明 |
|------|------|
| `default` | 官方 PyPI |
| `tsinghua` / `aliyun` / `douban` / `ustc` / `tencent` | 国内镜像 |

### Go Module Proxy 切换

```bash
spark magic go list
spark magic go use goproxy
spark magic go current
```

### Node.js npm Registry 切换

```bash
spark magic node list
spark magic node use taobao
spark magic node current
```

### 项目目录清理

```bash
spark magic clean              # node_modules + package-lock.json + .venv
spark magic clean -m node
spark magic clean -m python
```

---

## 使用参数

镜像切换命令（pip/go/node）共享子命令：`list` / `use <name>` / `current`。

`store` 子命令：`set <root>` / `status` / `env` / `unset`。

## 相关文档

- [Magic 命令规格](../spec/magic.md)
