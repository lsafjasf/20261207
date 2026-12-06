package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"repomigrate/internal/migrate"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// runCLI 是可测试的命令分发入口。
func runCLI(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		return cmdDemo(nil, out, errOut)
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "demo":
		return cmdDemo(rest, out, errOut)
	case "plan":
		return cmdPlan(rest, out, errOut)
	case "run":
		return cmdRun(rest, out, errOut)
	case "rollback":
		return cmdRollback(rest, out, errOut)
	case "confirm":
		return cmdConfirm(rest, out, errOut)
	case "serve":
		return cmdServe(rest, out, errOut)
	case "-h", "--help", "help":
		printUsage(out)
		return 0
	default:
		fmt.Fprintf(errOut, "未知子命令: %q\n\n", cmd)
		printUsage(errOut)
		return 2
	}
}

type commonFlags struct {
	manifest       string
	archive        string
	state          string
	confirmOverlay string
	addr           string
	strict         bool
}

func bindCommon(fs *flag.FlagSet, c *commonFlags) {
	fs.StringVar(&c.manifest, "manifest", "mock/scenario.json", "迁移场景清单 JSON 路径")
	fs.StringVar(&c.archive, "archive", "archive", "回执/批次记录/回滚点归档目录")
	fs.StringVar(&c.state, "state", "data/state.json", "生效版本状态 JSON 路径")
	fs.StringVar(&c.confirmOverlay, "confirm-overlay", "data/confirmations.json", "运行时确认覆盖层 JSON 路径")
	fs.StringVar(&c.addr, "addr", ":8080", "serve 子命令监听地址")
	fs.BoolVar(&c.strict, "strict", false, "run 时回执状态非 succeeded 则以退出码 1 结束")
}

func (c commonFlags) config() migrate.Config {
	return migrate.Config{
		ManifestPath:       c.manifest,
		ArchiveDir:         c.archive,
		StatePath:          c.state,
		ConfirmOverlayPath: c.confirmOverlay,
	}
}

func parseFlags(name string, rest []string, errOut io.Writer) (*flag.FlagSet, *commonFlags, bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	c := &commonFlags{}
	bindCommon(fs, c)
	if err := fs.Parse(rest); err != nil {
		return fs, c, errors.Is(err, flag.ErrHelp)
	}
	return fs, c, false
}

func cmdPlan(rest []string, out, errOut io.Writer) int {
	_, c, help := parseFlags("plan", rest, errOut)
	if help {
		return 0
	}
	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	plan := svc.ComputePlan()
	if err := svc.Archiver().WritePlan(plan); err != nil {
		fmt.Fprintf(errOut, "归档计划失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderPlan(plan))
	return 0
}

func cmdRun(rest []string, out, errOut io.Writer) int {
	_, c, help := parseFlags("run", rest, errOut)
	if help {
		return 0
	}
	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	receipt, err := svc.Run()
	if err != nil {
		fmt.Fprintf(errOut, "迁移执行失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderReceipt(receipt))
	if c.strict && receipt.Status != "succeeded" {
		return 1
	}
	return 0
}

func cmdRollback(rest []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	fs.SetOutput(errOut)
	c := &commonFlags{}
	bindCommon(fs, c)
	repo := fs.String("repo", "", "要回退的仓库 ID，如 auth/token")
	to := fs.String("to", "", "回退目标已发布版本，如 v2.0.1")
	operator := fs.String("operator", "cli", "操作人")
	reason := fs.String("reason", "", "回退原因")
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *repo == "" || *to == "" {
		fmt.Fprintln(errOut, "rollback 需要 -repo 与 -to 参数")
		return 2
	}
	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	rec, err := svc.Rollback(migrate.RollbackRequest{
		Repo: *repo, ToVersion: *to, Operator: *operator, Reason: *reason,
	})
	if err != nil {
		fmt.Fprintf(errOut, "回退失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderRollback(rec))
	return 0
}

func cmdConfirm(rest []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("confirm", flag.ContinueOnError)
	fs.SetOutput(errOut)
	c := &commonFlags{}
	bindCommon(fs, c)
	repo := fs.String("repo", "", "受影响下游仓库 ID")
	upstream := fs.String("upstream", "", "被切换的上游仓库 ID")
	version := fs.String("version", "", "上游目标版本")
	confirmed := fs.Bool("confirmed", true, "是否确认")
	by := fs.String("by", "cli", "确认人")
	note := fs.String("note", "", "备注")
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *repo == "" || *upstream == "" || *version == "" {
		fmt.Fprintln(errOut, "confirm 需要 -repo、-upstream、-version 参数")
		return 2
	}
	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	conf, err := svc.Confirm(*repo, *upstream, *version, *confirmed, *by, *note)
	if err != nil {
		fmt.Fprintf(errOut, "确认失败: %v\n", err)
		return 1
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(conf); err != nil {
		fmt.Fprintf(errOut, "输出确认记录失败: %v\n", err)
		return 1
	}
	return 0
}

func cmdServe(rest []string, out, errOut io.Writer) int {
	_, c, help := parseFlags("serve", rest, errOut)
	if help {
		return 0
	}
	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	srv := migrate.NewHTTPServer(svc)
	log.Printf("多仓库迁移服务监听 %s（清单 %s，归档 %s）", c.addr, c.manifest, c.archive)
	if err := http.ListenAndServe(c.addr, srv.Handler()); err != nil {
		fmt.Fprintf(errOut, "服务退出: %v\n", err)
		return 1
	}
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `repomigrate — 多仓库发布版本依赖迁移编排（Go 1.24 标准库）

用法:
  go run . [demo] [flags]   运行内置完整演示（迁移 + 三种回退/确认路径），生成 archive/ 证据
  go run . plan [flags]     计算依赖批次与版本约束，打印计划并写 archive/plan.json
  go run . run [flags]      按批次执行迁移，写回执与 batch-N 执行/回滚归档
  go run . rollback -repo <id> -to <version> [flags]
                            已发布版本回退：重新校验 mock 构建与确认闸门
  go run . confirm -repo <下游> -upstream <上游> -version <v> [-confirmed=false]
                            登记受影响仓库确认（持久化到确认覆盖层）
  go run . serve [-addr :8080] [flags]
                            启动 HTTP 服务（/api/v1/plan|runs|rollback|confirmations ...）

通用标志:
  -manifest string        场景清单（默认 mock/scenario.json）
  -archive string         归档目录（默认 archive）
  -state string           生效版本状态（默认 data/state.json）
  -confirm-overlay string  运行时确认覆盖层（默认 data/confirmations.json）

测试:
  go test ./...
`)
}
