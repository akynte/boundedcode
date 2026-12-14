//go:build ignore

package main

import (
	"fmt"
	"os"

	"github.com/akynte/boundedcode/internal/benchmark"
)

func main() {
	tasks, err := benchmark.LoadTasks("benchmarks/harness-2026-12/tasks")
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	for _, t := range tasks {
		var hidden []string
		for _, h := range t.Hidden {
			hidden = append(hidden, h.Repo+":"+h.Path)
		}
		fmt.Printf("%-26s cat=%-15s lang=%-10s fixture=%-14s repos=%v\n", t.ID, t.Category, t.Language, t.Fixture, t.Repos)
		fmt.Printf("%-26s   group=%s capability=%s split=%s provenance=%s/%s@%s checks=%d hidden=%v\n",
			"", t.Group, t.Capability, t.Split, t.Provenance.Kind, t.Provenance.Upstream, t.Provenance.IssueDate, len(t.Checks), hidden)
	}
}
