package main

import (
	"encoding/json"

	"fmt"
	"io"
	"path/filepath"

	"lazynoodle/loop"
	"lazynoodle/tui"
)

// The scheduler owns pending review order. Do not maintain a second queue or
// automatically dispatch tests on a different order after a concurrent merge.
func verifyQueue(root string, out io.Writer) error {
	items, err := loop.ReadPendingReview(filepath.Join(root, ".noodle"))
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "No pending reviews / 暂无待审工单")
		return nil
	}
	for i, item := range items {
		e, err := tui.VerifyOrder(root, item.OrderID, false, io.Discard)
		if err != nil {
			fmt.Fprintf(out, "%d  %q  blocked  %q\n", i+1, item.OrderID, err.Error())
			continue
		}
		fmt.Fprintf(out, "%d  %q  %s  %.10s → %.10s  %q\n", i+1, item.OrderID, e.State, e.Base, e.Head, item.Title)
	}
	return nil
}

func printVerification(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
