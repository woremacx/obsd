package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type Config struct {
	VaultDir string   `json:"vault_dir"`
	Tags     []string `json:"tags"`
}

func loadConfig() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("cannot get home directory: %w", err)
	}

	cfgPath := configPath()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return Config{}, fmt.Errorf("cannot read config %s: %w", cfgPath, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("cannot parse config: %w", err)
	}

	if cfg.VaultDir == "" {
		return Config{}, fmt.Errorf("vault_dir is required in config")
	}

	// expand ~ in vault_dir
	if strings.HasPrefix(cfg.VaultDir, "~/") {
		cfg.VaultDir = filepath.Join(home, cfg.VaultDir[2:])
	}

	return cfg, nil
}

func isTextFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	buf := make([]byte, 1024)
	n, err := f.Read(buf)
	if err != nil {
		return false, err
	}
	buf = buf[:n]

	// check for null bytes (common indicator of binary)
	if bytes.ContainsRune(buf, 0) {
		return false, nil
	}

	// check if valid UTF-8
	if !utf8.Valid(buf) {
		return false, nil
	}

	return true, nil
}

func buildMarkdown(title string, date time.Time, tags []string, body string) string {
	var sb strings.Builder

	sb.WriteString("---\n")
	sb.WriteString(fmt.Sprintf("title: %q\n", title))
	sb.WriteString(fmt.Sprintf("date: %s\n", date.Format(time.RFC3339)))
	if len(tags) > 0 {
		sb.WriteString("tags:\n")
		for _, tag := range tags {
			sb.WriteString(fmt.Sprintf("  - %s\n", tag))
		}
	}
	sb.WriteString("---\n\n")
	sb.WriteString(body)

	// ensure trailing newline
	if !strings.HasSuffix(body, "\n") {
		sb.WriteString("\n")
	}

	return sb.String()
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "obsd.json")
}

func genConf() {
	example := Config{
		VaultDir: "~/Documents/Obsidian/Vault",
		Tags:     []string{"imported"},
	}
	data, _ := json.MarshalIndent(example, "", "  ")
	fmt.Printf("# config file: %s\n", configPath())
	fmt.Println(string(data))
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: obsd [options] <file>

Save a text file to Obsidian vault with frontmatter.

Options:
  -genconf    Print example config JSON and config file path
  -h          Show this help

Config: %s

The output file is named YYYYMMDD_HHmmss.md based on the file's
modification timestamp, with YAML frontmatter (title, date, tags).
`, configPath())
}

func run() error {
	if len(os.Args) < 2 {
		usage()
		return nil
	}

	switch os.Args[1] {
	case "-h", "-help", "--help":
		usage()
		return nil
	case "-genconf":
		genConf()
		return nil
	}

	srcPath := os.Args[1]

	// check file exists
	info, err := os.Stat(srcPath)
	if err != nil {
		return fmt.Errorf("cannot stat %s: %w", srcPath, err)
	}

	// check if text
	isText, err := isTextFile(srcPath)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", srcPath, err)
	}
	if !isText {
		return fmt.Errorf("%s is not a text file", srcPath)
	}

	// load config
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// read file content
	content, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", srcPath, err)
	}

	// file timestamp
	modTime := info.ModTime()

	// build output
	title := filepath.Base(srcPath)
	md := buildMarkdown(title, modTime, cfg.Tags, string(content))

	// output filename from timestamp
	outName := modTime.Format("20060102_150405") + ".md"
	outPath := filepath.Join(cfg.VaultDir, outName)

	// ensure vault dir exists
	if err := os.MkdirAll(cfg.VaultDir, 0755); err != nil {
		return fmt.Errorf("cannot create vault directory: %w", err)
	}

	if err := os.WriteFile(outPath, []byte(md), 0644); err != nil {
		return fmt.Errorf("cannot write %s: %w", outPath, err)
	}

	fmt.Printf("saved: %s\n", outPath)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "obsd: %s\n", err)
		os.Exit(1)
	}
}
