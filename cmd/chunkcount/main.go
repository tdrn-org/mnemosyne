// Throwaway verification helper: parses the production vault with the production
// parser settings and reports the chunk count, so it can be compared against what
// the store actually holds after the sync.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/tdrn-org/mnemosyne/config"
	"github.com/tdrn-org/mnemosyne/internal/parser/markdown"
	"github.com/tdrn-org/mnemosyne/internal/tokenizer"
)

func main() {
	root := "/home/judy/obsidian-vault"
	filter := config.PathFilter{Path: root, Exclude: []string{".trash", ".obsidian"}}
	tk := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser("Wissensspeicher", tk)
	type row struct {
		chunks int
		path   string
	}
	rows := make([]row, 0, 200)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !filter.Match(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ".md" {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		chunks, err := parser.Parse(time.Now(), rel, source, 512)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		rows = append(rows, row{len(chunks), rel})
		return nil
	})
	if err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	total := 0
	for _, r := range rows {
		total += r.chunks
		fmt.Printf("%4d  %s\n", r.chunks, r.path)
	}
	fmt.Printf("\nfiles=%d chunks=%d\n", len(rows), total)
}
