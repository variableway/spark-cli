# System Utilities

## Overview

`spark magic` provides day-to-day system utilities: DNS cache flushing, package-manager mirror switching, directory cleaning, and **unified toolchain data directories (`store`)**.

## Core Capabilities

### Unified toolchain root (`store`)

Point large, rebuildable tool data at one root (e.g. a NAS/cloud mount). Binaries stay on local disk.

```bash
spark magic store set /path/to/infra
spark magic store status
spark magic store env
spark magic store unset
```

| Subpath under root | Tool | How it is applied |
|--------------------|------|-------------------|
| `pnpm/` | pnpm global store | `pnpm config set store-dir --global` |
| `npm/` | npm cache | `npm config set cache` |
| `bun/` | bun install cache | `BUN_INSTALL_CACHE_DIR` |
| `uv/cache/` | uv package cache | `UV_CACHE_DIR` |
| `uv/python/` | uv-managed CPython | `UV_PYTHON_INSTALL_DIR` |
| `uv/venvs/` | optional shared venv root | `UV_PROJECT_ENVIRONMENT` (`--venv`) |
| `golang/pkg/mod/` | Go module cache | `go env -w GOMODCACHE=...` |
| `rust/cargo/registry/` | Cargo registry data | symlink `~/.cargo/registry` |
| `rustup/toolchains/` | rustup toolchains | symlink `~/.rustup/toolchains` |
| `env.sh` | managed shell exports | sourced from shell rc |

**Kept local**: `GOCACHE`, `GOTMPDIR`, `~/.cargo/bin`, project sources / `node_modules` / `.next`.

**Do not** set `pnpm_config_store_dir` in the environment — env overrides config and splits stores. SMB has no hardlinks, so pnpm on a network store falls back to copy (slower installs are expected).

### DNS Flush

One-shot DNS cache flush; supports macOS, Windows, and Linux.

```bash
spark magic flush-dns
```

### Python pip Mirror Switching

Manage pip mirror configuration to alleviate slow PyPI access in China.

```bash
spark magic pip list          # List available mirrors
spark magic pip use tsinghua  # Switch to the Tsinghua mirror
spark magic pip current       # Show the current mirror
```

Available mirrors:

| Name | Provider |
|------|----------|
| `default` | Official PyPI |
| `tsinghua` | Tsinghua University |
| `aliyun` | Alibaba Cloud |
| `douban` | Douban |
| `ustc` | University of Science and Technology of China |
| `tencent` | Tencent Cloud |

### Go Module Proxy Switching

Manage Go module proxy configuration.

```bash
spark magic go list         # List available proxies
spark magic go use goproxy  # Switch to goproxy.cn
spark magic go current      # Show the current proxy
```

Available proxies:

| Name | Provider |
|------|----------|
| `default` | Go Official |
| `aliyun` | Alibaba Cloud |
| `tsinghua` | Tsinghua University |
| `goproxy` | goproxy.cn |
| `ustc` | University of Science and Technology of China |
| `nju` | Nanjing University |

### Node.js npm Registry Switching

Manage the npm registry configuration.

```bash
spark magic node list       # List available registries
spark magic node use taobao # Switch to the Taobao mirror
spark magic node current    # Show the current registry
```

Available registries:

| Name | Provider |
|------|----------|
| `default` | npm Official |
| `taobao` | Taobao |
| `aliyun` | Alibaba Cloud |
| `tencent` | Tencent Cloud |
| `huawei` | Huawei Cloud |
| `ustc` | University of Science and Technology of China |

### Project Directory Cleaning

Recursively clean `node_modules` and `.venv` directories plus `package-lock.json` files to free disk space.

```bash
spark magic clean           # Clean node_modules, package-lock.json and .venv
spark magic clean -m node   # Only node_modules and package-lock.json
spark magic clean -m python # Only .venv
```

## Parameters

The three mirror-switch commands (pip/go/node) share the same subcommand structure:

| Subcommand | Argument | Description |
|------------|----------|-------------|
| `list` | — | List available mirrors |
| `use` | `<name>` | Switch to the named mirror |
| `current` | — | Show the current configuration |

## Related

- [Magic Command Spec](/en/spec/magic)
