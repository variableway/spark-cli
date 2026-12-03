package magic

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Toolchain layout under <root>:
//
//	pnpm/               pnpm global store (storeDir; real store at pnpm/v11)
//	npm/                npm cache
//	bun/                bun install cache
//	uv/cache            UV_CACHE_DIR
//	uv/python           UV_PYTHON_INSTALL_DIR
//	uv/venvs            optional shared project venv root (opt-in)
//	golang/pkg/mod      GOMODCACHE
//	golang/bin          GOPATH/bin (optional; tools stay callable via PATH)
//	rust/cargo          CARGO_HOME substitute data (registry etc.)
//	rustup              RUSTUP_HOME
//	env.sh              managed shell exports (sourced from shell rc)
const (
	storeEnvFileName   = "env.sh"
	storeSparkKey      = "toolchain_root"
	storeRCMarkerBegin = "# >>> spark magic store >>>"
	storeRCMarkerEnd   = "# <<< spark magic store <<<"
)

type storePaths struct {
	Root string
}

func newStorePaths(root string) storePaths {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return storePaths{Root: abs}
}

func (p storePaths) rel(parts ...string) string {
	return filepath.Join(append([]string{p.Root}, parts...)...)
}

func (p storePaths) all() map[string]string {
	return map[string]string{
		"pnpm":          p.rel("pnpm"),
		"npm":           p.rel("npm"),
		"bun":           p.rel("bun"),
		"uv.cache":      p.rel("uv", "cache"),
		"uv.python":     p.rel("uv", "python"),
		"uv.venvs":      p.rel("uv", "venvs"),
		"golang.mod":    p.rel("golang", "pkg", "mod"),
		"golang.gopath": p.rel("golang"),
		"rust.cargo":    p.rel("rust", "cargo"),
		"rustup":        p.rel("rustup"),
		"env":           p.rel(storeEnvFileName),
	}
}

// storeDirs lists directories to create on set.
func (p storePaths) storeDirs() []string {
	return []string{
		p.rel("pnpm"),
		p.rel("npm"),
		p.rel("bun"),
		p.rel("uv", "cache"),
		p.rel("uv", "python"),
		p.rel("uv", "venvs"),
		p.rel("golang", "pkg", "mod"),
		p.rel("golang", "bin"),
		p.rel("rust", "cargo", "registry"),
		p.rel("rustup", "toolchains"),
	}
}

// envExports returns shell lines managed into env.sh.
// Keep GOCACHE / GOTMPDIR local: hot compile I/O must not hit SMB.
func (p storePaths) envExports(withVenv bool) []string {
	lines := []string{
		"export UV_CACHE_DIR=" + shellQuote(p.rel("uv", "cache")),
		"export UV_PYTHON_INSTALL_DIR=" + shellQuote(p.rel("uv", "python")),
		"export BUN_INSTALL_CACHE_DIR=" + shellQuote(p.rel("bun")),
		"export RUSTUP_HOME=" + shellQuote(p.rel("rustup")),
		"# CARGO_HOME left default so ~/.cargo/bin stays on local disk",
		"# GOCACHE / GOTMPDIR intentionally local (hot build I/O)",
	}
	if withVenv {
		lines = append(lines,
			"# All project venvs share one path — only for single-project workflows",
			"export UV_PROJECT_ENVIRONMENT="+shellQuote(p.rel("uv", "venvs", "default")),
		)
	}
	return lines
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

var (
	storeWithVenv  bool
	storeNoShellRc bool
	storeSkipTools bool
	storeDryRun    bool
	// storeEnvPathOverride is for tests; empty means ~/.config/spark/toolchain.env
	storeEnvPathOverride string
)

var storeCmd = &cobra.Command{
	Use:   "store",
	Short: "Unify toolchain data dirs under one root (node/pnpm/bun/uv/go/rust)",
	Long: `Point large, rebuildable toolchain data at one directory (e.g. a NAS/cloud mount).

Covered tools:
  - pnpm   global storeDir
  - npm    cache
  - bun    BUN_INSTALL_CACHE_DIR
  - uv     UV_CACHE_DIR, UV_PYTHON_INSTALL_DIR (+ optional UV_PROJECT_ENVIRONMENT)
  - go     GOMODCACHE (go env -w)
  - rust   RUSTUP_HOME + cargo registry symlink under <root>/rust/cargo

Left on local disk on purpose:
  - GOCACHE / GOTMPDIR (Go compile cache — hot I/O)
  - ~/.cargo/bin (cargo/rustc binaries)
  - project sources, node_modules, .next (run projects from local disk, or
    put the project itself on the mount if you need venvs/modules there)

Examples:
  spark magic store set /Users/patrick/lazycat_automount/innate/infra
  spark magic store set /Volumes/nas/infra --venv
  spark magic store status
  spark magic store env
  spark magic store unset`,
}

var storeSetCmd = &cobra.Command{
	Use:   "set <root>",
	Short: "Create layout under <root> and apply all tool configs",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return applyStore(args[0])
	},
}

var storeStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show configured root and each tool's effective path",
	RunE: func(cmd *cobra.Command, args []string) error {
		return showStoreStatus()
	},
}

var storeEnvCmd = &cobra.Command{
	Use:   "env",
	Short: "Print managed shell exports (and RC snippet if needed)",
	RunE: func(cmd *cobra.Command, args []string) error {
		root := viper.GetString(storeSparkKey)
		if root == "" {
			return fmt.Errorf("no toolchain_root in config; run: spark magic store set <root>")
		}
		p := newStorePaths(root)
		for _, line := range p.envExports(storeWithVenv) {
			fmt.Println(line)
		}
		fmt.Println()
		fmt.Println("# Ensure ~/.zshrc (or bashrc) contains:")
		fmt.Println(storeRCMarkerBegin)
		fmt.Println(`[ -f "$HOME/.config/spark/toolchain.env" ] && . "$HOME/.config/spark/toolchain.env"`)
		fmt.Println(storeRCMarkerEnd)
		return nil
	},
}

var storeUnsetCmd = &cobra.Command{
	Use:   "unset",
	Short: "Remove spark-managed env/RC hooks (tool files left in place)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return unsetStore()
	},
}

func init() {
	storeSetCmd.Flags().BoolVar(&storeWithVenv, "venv", false, "also export UV_PROJECT_ENVIRONMENT to <root>/uv/venvs/default")
	storeSetCmd.Flags().BoolVar(&storeNoShellRc, "no-rc", false, "do not touch shell rc; only write env.sh")
	storeSetCmd.Flags().BoolVar(&storeSkipTools, "skip-tools", false, "only write env.sh + dirs; skip pnpm/npm/go invocations")
	storeSetCmd.Flags().BoolVar(&storeDryRun, "dry-run", false, "print actions without writing")
	storeEnvCmd.Flags().BoolVar(&storeWithVenv, "venv", false, "include UV_PROJECT_ENVIRONMENT line")

	storeCmd.AddCommand(storeSetCmd)
	storeCmd.AddCommand(storeStatusCmd)
	storeCmd.AddCommand(storeEnvCmd)
	storeCmd.AddCommand(storeUnsetCmd)
	MagicCmd.AddCommand(storeCmd)
}

func applyStore(root string) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("root path is required")
	}
	p := newStorePaths(root)

	if storeDryRun {
		pterm.Info.Printf("[dry-run] root=%s\n", p.Root)
		for _, d := range p.storeDirs() {
			pterm.Printf("  mkdir %s\n", d)
		}
		for _, line := range p.envExports(storeWithVenv) {
			pterm.Printf("  env  %s\n", line)
		}
		if !storeSkipTools {
			pterm.Println("  pnpm config set store-dir --global")
			pterm.Println("  npm config set cache")
			pterm.Println("  go env -w GOMODCACHE=...")
			pterm.Println("  symlink rust cargo registry + rustup toolchains")
		}
		if !storeNoShellRc {
			pterm.Printf("  write %s + source block in shell rc\n", managedEnvPath())
		}
		return nil
	}

	// Mount must be writable.
	if err := os.MkdirAll(p.Root, 0o755); err != nil {
		return fmt.Errorf("root not writable: %w", err)
	}
	for _, d := range p.storeDirs() {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	// Persist root in ~/.spark.yaml
	viper.Set(storeSparkKey, p.Root)
	if err := viper.WriteConfig(); err != nil {
		// Config may not exist yet — create with only this key if needed.
		if _, statErr := os.Stat(viper.ConfigFileUsed()); statErr != nil {
			home, herr := os.UserHomeDir()
			if herr != nil {
				return fmt.Errorf("write spark config: %w", err)
			}
			cfgPath := filepath.Join(home, ".spark.yaml")
			if werr := os.WriteFile(cfgPath, []byte(fmt.Sprintf("%s: %s\n", storeSparkKey, p.Root)), 0o644); werr != nil {
				return fmt.Errorf("write %s: %w", cfgPath, werr)
			}
			viper.SetConfigFile(cfgPath)
		} else {
			return fmt.Errorf("save toolchain_root: %w", err)
		}
	}

	// Managed env file (stable path for shell rc).
	envPath := managedEnvPath()
	if err := os.MkdirAll(filepath.Dir(envPath), 0o755); err != nil {
		return err
	}
	body := "# Generated by spark magic store — do not edit; re-run: spark magic store set\n" +
		strings.Join(p.envExports(storeWithVenv), "\n") + "\n"
	if err := os.WriteFile(envPath, []byte(body), 0o644); err != nil {
		return fmt.Errorf("write env file: %w", err)
	}
	// Also keep a copy under root for portability.
	if err := os.WriteFile(p.rel(storeEnvFileName), []byte(body), 0o644); err != nil {
		pterm.Warning.Printf("skip root env.sh: %v\n", err)
	}

	var toolErrs []string
	if !storeSkipTools {
		toolErrs = append(toolErrs, applyPnpmStore(p)...)
		toolErrs = append(toolErrs, applyNpmCache(p)...)
		toolErrs = append(toolErrs, applyGoModcache(p)...)
		toolErrs = append(toolErrs, applyRustLinks(p)...)
	}

	if !storeNoShellRc {
		if err := ensureShellRC(envPath); err != nil {
			toolErrs = append(toolErrs, err.Error())
		}
	}

	pterm.Success.Printf("Toolchain root → %s\n", p.Root)
	pterm.Info.Printf("Env file: %s\n", envPath)
	pterm.Println("Layout:")
	for _, d := range p.storeDirs() {
		rel, _ := filepath.Rel(p.Root, d)
		if rel == "." {
			rel = "."
		}
		pterm.Printf("  %s/\n", rel)
	}
	pterm.Println("Reload shell (or open a new terminal), then verify: spark magic store status")

	if len(toolErrs) > 0 {
		pterm.Println()
		pterm.Warning.Println("Some tool-specific steps failed (env still written):")
		for _, e := range toolErrs {
			pterm.Printf("  - %s\n", e)
		}
	}
	return nil
}

func managedEnvPath() string {
	if storeEnvPathOverride != "" {
		return storeEnvPathOverride
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "spark-toolchain.env")
	}
	return filepath.Join(home, ".config", "spark", "toolchain.env")
}

func applyPnpmStore(p storePaths) []string {
	var errs []string
	store := p.rel("pnpm")
	if _, err := exec.LookPath("pnpm"); err != nil {
		errs = append(errs, "pnpm not in PATH (env only; set storeDir later via pnpm config set store-dir)")
		return errs
	}
	// Do NOT set pnpm_config_store_dir env — env overrides config and splits stores.
	cmd := exec.Command("pnpm", "config", "set", "store-dir", store, "--global")
	if out, err := cmd.CombinedOutput(); err != nil {
		errs = append(errs, fmt.Sprintf("pnpm config set: %v (%s)", err, strings.TrimSpace(string(out))))
	}
	return errs
}

func applyNpmCache(p storePaths) []string {
	var errs []string
	cache := p.rel("npm")
	if _, err := exec.LookPath("npm"); err != nil {
		errs = append(errs, "npm not in PATH")
		return errs
	}
	cmd := exec.Command("npm", "config", "set", "cache", cache, "--location=user")
	if out, err := cmd.CombinedOutput(); err != nil {
		// Older npm without --location
		cmd = exec.Command("npm", "config", "set", "cache", cache)
		if out2, err2 := cmd.CombinedOutput(); err2 != nil {
			errs = append(errs, fmt.Sprintf("npm config set: %v (%s)", err2, strings.TrimSpace(string(out2))))
		}
		_ = out
	}
	return errs
}

func applyGoModcache(p storePaths) []string {
	var errs []string
	modcache := p.rel("golang", "pkg", "mod")
	if _, err := exec.LookPath("go"); err != nil {
		errs = append(errs, "go not in PATH")
		return errs
	}
	cmd := exec.Command("go", "env", "-w", "GOMODCACHE="+modcache)
	if out, err := cmd.CombinedOutput(); err != nil {
		errs = append(errs, fmt.Sprintf("go env -w GOMODCACHE: %v (%s)", err, strings.TrimSpace(string(out))))
	}
	return errs
}

// applyRustLinks mirrors existing NAS layout: local ~/.cargo & ~/.rustup
// entry points symlink into <root>. Binaries stay under ~/.cargo/bin if
// CARGO_HOME is not redirected — we only link registry + toolchains data.
func applyRustLinks(p storePaths) []string {
	var errs []string
	home, err := os.UserHomeDir()
	if err != nil {
		return []string{err.Error()}
	}

	cargoRegSrc := p.rel("rust", "cargo", "registry")
	cargoRegDst := filepath.Join(home, ".cargo", "registry")
	if err := linkDir(cargoRegSrc, cargoRegDst); err != nil {
		errs = append(errs, "cargo registry: "+err.Error())
	}

	toolchainsSrc := p.rel("rustup", "toolchains")
	toolchainsDst := filepath.Join(home, ".rustup", "toolchains")
	if err := linkDir(toolchainsSrc, toolchainsDst); err != nil {
		errs = append(errs, "rustup toolchains: "+err.Error())
	}
	return errs
}

// linkDir points dst at src. If dst is a real directory, leave it and report
// (do not delete user data). If dst is a symlink elsewhere, replace it.
func linkDir(src, dst string) error {
	fi, err := os.Lstat(dst)
	if err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.Symlink(src, dst)
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		cur, _ := os.Readlink(dst)
		if cur == src {
			return nil
		}
		if err := os.Remove(dst); err != nil {
			return err
		}
		return os.Symlink(src, dst)
	}
	// Real directory already present — keep local data, don't clobber.
	return fmt.Errorf("%s exists as a real dir; move it aside then re-run", dst)
}

func ensureShellRC(envPath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	// Prefer zsh on macOS; fall back to bashrc.
	candidates := []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
	}
	block := fmt.Sprintf(
		"\n%s\n[ -f %s ] && . %s\n%s\n",
		storeRCMarkerBegin,
		shellQuote(envPath),
		shellQuote(envPath),
		storeRCMarkerEnd,
	)

	var target string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			target = c
			break
		}
	}
	if target == "" {
		target = candidates[0]
		if _, err := os.Stat(target); os.IsNotExist(err) {
			if err := os.WriteFile(target, []byte(block), 0o644); err != nil {
				return fmt.Errorf("create %s: %w", target, err)
			}
			pterm.Info.Printf("Created %s with spark store source block\n", target)
			return nil
		}
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	content := string(data)
	if strings.Contains(content, storeRCMarkerBegin) {
		return nil
	}
	f, err := os.OpenFile(target, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString(block); err != nil {
		return err
	}
	pterm.Info.Printf("Appended spark store source block to %s\n", target)
	return nil
}

func showStoreStatus() error {
	root := viper.GetString(storeSparkKey)
	rows := [][2]string{}
	if root == "" {
		pterm.Warning.Println("toolchain_root not set. Run: spark magic store set <root>")
	} else {
		pterm.Info.Printf("toolchain_root (spark config): %s\n", root)
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			pterm.Warning.Printf("  root missing or not a dir (NAS unmounted?): %s\n", root)
		}
		p := newStorePaths(root)
		rows = append(rows,
			[2]string{"expected pnpm store", p.rel("pnpm")},
			[2]string{"expected npm cache", p.rel("npm")},
			[2]string{"expected bun cache", p.rel("bun")},
			[2]string{"expected UV_CACHE_DIR", p.rel("uv", "cache")},
			[2]string{"expected GOMODCACHE", p.rel("golang", "pkg", "mod")},
		)
	}

	rows = append(rows,
		[2]string{"UV_CACHE_DIR (env)", os.Getenv("UV_CACHE_DIR")},
		[2]string{"UV_PYTHON_INSTALL_DIR (env)", os.Getenv("UV_PYTHON_INSTALL_DIR")},
		[2]string{"UV_PROJECT_ENVIRONMENT (env)", os.Getenv("UV_PROJECT_ENVIRONMENT")},
		[2]string{"BUN_INSTALL_CACHE_DIR (env)", os.Getenv("BUN_INSTALL_CACHE_DIR")},
		[2]string{"RUSTUP_HOME (env)", os.Getenv("RUSTUP_HOME")},
		[2]string{"GOMODCACHE (go env)", goEnv("GOMODCACHE")},
		[2]string{"GOCACHE (local expected)", goEnv("GOCACHE")},
		[2]string{"pnpm store-dir", pnpmStoreDir()},
		[2]string{"npm cache", npmCache()},
		[2]string{"cargo registry link", readLinkOrPath(filepath.Join(userHome(), ".cargo", "registry"))},
		[2]string{"rustup toolchains link", readLinkOrPath(filepath.Join(userHome(), ".rustup", "toolchains"))},
		[2]string{"env file", managedEnvPath()},
	)

	data := [][]string{{"Key", "Value"}}
	for _, r := range rows {
		v := r[1]
		if v == "" {
			v = "(unset)"
		}
		data = append(data, []string{r[0], v})
	}
	if err := pterm.DefaultTable.WithHasHeader().WithData(data).Render(); err != nil {
		return err
	}
	return nil
}

func userHome() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

func goEnv(key string) string {
	if _, err := exec.LookPath("go"); err != nil {
		return ""
	}
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func pnpmStoreDir() string {
	if _, err := exec.LookPath("pnpm"); err != nil {
		return ""
	}
	out, err := exec.Command("pnpm", "config", "get", "store-dir", "--global").Output()
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	if strings.HasPrefix(s, "[WARN]") || strings.Contains(s, "\n") {
		// take last non-empty line
		lines := strings.Split(s, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			t := strings.TrimSpace(lines[i])
			if t != "" && !strings.HasPrefix(t, "[") {
				return t
			}
		}
	}
	return s
}

func npmCache() string {
	if _, err := exec.LookPath("npm"); err != nil {
		return ""
	}
	out, err := exec.Command("npm", "config", "get", "cache").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func readLinkOrPath(path string) string {
	fi, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t, _ := os.Readlink(path)
		return t + " (symlink)"
	}
	return path + " (dir)"
}

func unsetStore() error {
	// Remove RC block
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for _, rc := range []string{filepath.Join(home, ".zshrc"), filepath.Join(home, ".bashrc")} {
		data, err := os.ReadFile(rc)
		if err != nil {
			continue
		}
		content := string(data)
		if !strings.Contains(content, storeRCMarkerBegin) {
			continue
		}
		start := strings.Index(content, storeRCMarkerBegin)
		end := strings.Index(content, storeRCMarkerEnd)
		if end < 0 || end < start {
			continue
		}
		end += len(storeRCMarkerEnd)
		newContent := strings.TrimRight(content[:start], "\n") + "\n" + strings.TrimLeft(content[end:], "\n")
		if err := os.WriteFile(rc, []byte(newContent), 0o644); err != nil {
			return err
		}
		pterm.Info.Printf("Removed spark store block from %s\n", rc)
	}

	// Clear spark config key if present
	if viper.IsSet(storeSparkKey) {
		viper.Set(storeSparkKey, nil)
		// Viper cannot delete a key easily; rewrite is best-effort via WriteConfig after unset
		_ = viper.WriteConfig()
	}

	pterm.Success.Println("Removed shell RC hooks.")
	pterm.Info.Println("Tool configs (pnpm storeDir, go GOMODCACHE, …) were not reset; re-apply defaults manually if needed.")
	pterm.Info.Println("Open a new shell to drop old exports.")
	return nil
}

// ensure runtime import used (windows path checks etc.)
var _ = runtime.GOOS
