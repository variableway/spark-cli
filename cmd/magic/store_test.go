package magic

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/viper"
)

var _ = Describe("Store", func() {
	Describe("newStorePaths", func() {
		It("builds absolute layout under root", func() {
			p := newStorePaths("/tmp/spark-store-root")
			Expect(p.Root).To(Equal("/tmp/spark-store-root"))
			Expect(p.rel("pnpm")).To(Equal(filepath.Join("/tmp/spark-store-root", "pnpm")))
			Expect(p.rel("golang", "pkg", "mod")).To(Equal(filepath.Join("/tmp/spark-store-root", "golang", "pkg", "mod")))
		})
	})

	Describe("storeDirs", func() {
		It("covers node/pnpm/bun/uv/go/rust", func() {
			p := newStorePaths("/data/infra")
			dirs := p.storeDirs()
			joined := strings.Join(dirs, "\n")
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "pnpm")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "npm")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "bun")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "uv", "cache")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "golang", "pkg", "mod")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "rust", "cargo", "registry")))
			Expect(joined).To(ContainSubstring(filepath.Join("/data/infra", "rustup", "toolchains")))
		})
	})

	Describe("envExports", func() {
		It("exports uv, bun, rustup and keeps GOCACHE local", func() {
			p := newStorePaths("/data/infra")
			body := strings.Join(p.envExports(false), "\n")
			Expect(body).To(ContainSubstring("UV_CACHE_DIR="))
			Expect(body).To(ContainSubstring("BUN_INSTALL_CACHE_DIR="))
			Expect(body).To(ContainSubstring("RUSTUP_HOME="))
			Expect(body).To(ContainSubstring("GOCACHE"))
			Expect(body).NotTo(ContainSubstring("export GOCACHE="))
			Expect(body).NotTo(ContainSubstring("UV_PROJECT_ENVIRONMENT="))
		})

		It("adds UV_PROJECT_ENVIRONMENT only with --venv", func() {
			p := newStorePaths("/data/infra")
			body := strings.Join(p.envExports(true), "\n")
			Expect(body).To(ContainSubstring("UV_PROJECT_ENVIRONMENT="))
			Expect(body).To(ContainSubstring(filepath.Join("/data/infra", "uv", "venvs", "default")))
		})
	})

	Describe("shellQuote", func() {
		It("single-quotes paths", func() {
			Expect(shellQuote("/a/b")).To(Equal("'/a/b'"))
			Expect(shellQuote("/a'b")).To(Equal(`'/a'\''b'`))
		})
	})

	Describe("linkDir", func() {
		var src, dst string

		BeforeEach(func() {
			root := GinkgoT().TempDir()
			src = filepath.Join(root, "src")
			dst = filepath.Join(root, "dst")
			Expect(os.MkdirAll(src, 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(src, "f"), []byte("x"), 0o644)).To(Succeed())
		})

		It("creates symlink when dst missing", func() {
			Expect(linkDir(src, dst)).To(Succeed())
			fi, err := os.Lstat(dst)
			Expect(err).NotTo(HaveOccurred())
			Expect(fi.Mode() & os.ModeSymlink).NotTo(BeZero())
		})

		It("is idempotent when already linked to same src", func() {
			Expect(linkDir(src, dst)).To(Succeed())
			Expect(linkDir(src, dst)).To(Succeed())
		})

		It("replaces a symlink pointing elsewhere", func() {
			other := filepath.Join(filepath.Dir(src), "other")
			Expect(os.MkdirAll(other, 0o755)).To(Succeed())
			Expect(os.Symlink(other, dst)).To(Succeed())
			Expect(linkDir(src, dst)).To(Succeed())
			cur, err := os.Readlink(dst)
			Expect(err).NotTo(HaveOccurred())
			Expect(cur).To(Equal(src))
		})

		It("refuses to clobber a real directory", func() {
			Expect(os.MkdirAll(dst, 0o755)).To(Succeed())
			err := linkDir(src, dst)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("real dir"))
		})
	})

	Describe("applyStore dry-run", func() {
		It("does not create root when dry-run", func() {
			// dry-run path only prints; ensure no error with temp path
			storeDryRun = true
			storeSkipTools = true
			storeNoShellRc = true
			storeWithVenv = false
			defer func() {
				storeDryRun = false
				storeSkipTools = false
				storeNoShellRc = false
			}()
			root := filepath.Join(GinkgoT().TempDir(), "not-created")
			Expect(applyStore(root)).To(Succeed())
			_, err := os.Stat(root)
			Expect(os.IsNotExist(err)).To(BeTrue())
		})
	})

	Describe("applyStore full (local temp root)", func() {
		It("creates layout and writes env file without touching user config", func() {
			// Isolate viper + env path so tests never rewrite user config
			tmpCfg := filepath.Join(GinkgoT().TempDir(), "spark.yaml")
			Expect(os.WriteFile(tmpCfg, []byte("git:\n  username: test\n"), 0o644)).To(Succeed())
			viper.SetConfigFile(tmpCfg)
			Expect(viper.ReadInConfig()).To(Succeed())
			storeEnvPathOverride = filepath.Join(GinkgoT().TempDir(), "toolchain.env")
			defer func() { storeEnvPathOverride = "" }()

			storeDryRun = false
			storeSkipTools = true // avoid mutating machine pnpm/go/npm
			storeNoShellRc = true
			storeWithVenv = false
			defer func() {
				storeSkipTools = false
				storeNoShellRc = false
			}()

			root := filepath.Join(GinkgoT().TempDir(), "infra")
			Expect(applyStore(root)).To(Succeed())

			for _, rel := range []string{
				"pnpm", "npm", "bun",
				filepath.Join("uv", "cache"),
				filepath.Join("golang", "pkg", "mod"),
				filepath.Join("rust", "cargo", "registry"),
				filepath.Join("rustup", "toolchains"),
			} {
				fi, err := os.Stat(filepath.Join(root, rel))
				Expect(err).NotTo(HaveOccurred(), rel)
				Expect(fi.IsDir()).To(BeTrue())
			}

			envFile := filepath.Join(root, "env.sh")
			data, err := os.ReadFile(envFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).To(ContainSubstring("UV_CACHE_DIR="))
			Expect(string(data)).To(ContainSubstring("BUN_INSTALL_CACHE_DIR="))

			managed, err := os.ReadFile(storeEnvPathOverride)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(managed)).To(ContainSubstring("UV_CACHE_DIR="))

			cfg, err := os.ReadFile(tmpCfg)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(cfg)).To(ContainSubstring("toolchain_root"))
			Expect(string(cfg)).To(ContainSubstring(root))
		})
	})
})
