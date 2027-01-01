package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"lazynoodle/internal/acceptance"
	"lazynoodle/loop"
	"lazynoodle/tui"
)

func runVerify(args []string) error {
	const usage = "lazynoodle verify init | path | list | queue | next ORDER | run ORDER | show ORDER | history ORDER\nRun only in trusted projects. Checks execute local code. / 仅在可信项目中运行，验收会执行本地代码。"
	if len(args) == 0 || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(root, ".git")); err != nil {
		return errors.New("run from project root / 请在项目根目录运行")
	}
	path, err := tui.ContractPath(root)
	if err != nil {
		return err
	}
	if len(args) == 1 {
		switch args[0] {
		case "init":
			if err = acceptance.Init(path); err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		case "path":
			fmt.Println(path)
			return nil
		case "queue":
			return verifyQueue(root, os.Stdout)
		case "list":
			items, err := loop.ReadPendingReview(filepath.Join(root, ".noodle"))
			if err != nil {
				return err
			}
			for _, r := range items {
				fmt.Printf("%q\t%q\n", r.OrderID, r.Title)
			}
			if len(items) == 0 {
				fmt.Println("No pending reviews / 暂无待审工单")
			}
			return nil
		}
	}
	if len(args) == 2 && args[1] != "" {
		var e acceptance.Evidence
		switch args[0] {
		case "history":
			records, err := acceptance.History(path, args[1])
			if err != nil {
				return err
			}
			return printVerification(os.Stdout, records)
		case "next":
			e, err = tui.VerifyNext(root, args[1], nil, os.Stderr)
		case "run", "show":
			e, err = tui.VerifyOrder(root, args[1], args[0] == "run", os.Stderr)
		default:
			return errors.New(usage)
		}
		if e.State != "" {
			return errors.Join(err, printVerification(os.Stdout, e))
		}
		return err
	}
	return errors.New(usage)
}
