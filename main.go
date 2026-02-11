package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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

func isTextBytes(data []byte) bool {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	if bytes.ContainsRune(head, 0) {
		return false
	}
	return utf8.Valid(head)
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
	return isTextBytes(buf[:n]), nil
}

func isPipe() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice == 0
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

func codeFence(s string) string {
	max := 0
	cur := 0
	for _, c := range s {
		if c == '`' {
			cur++
			if cur > max {
				max = cur
			}
		} else {
			cur = 0
		}
	}
	n := max + 1
	if n < 3 {
		n = 3
	}
	return strings.Repeat("`", n)
}

func expandTags(tags []string, t time.Time) []string {
	out := make([]string, len(tags))
	for i, tag := range tags {
		out[i] = strings.ReplaceAll(tag, "%TODAY%", t.Format("2006-01-02"))
	}
	return out
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "obsd.json")
}

func genConf() {
	example := Config{
		VaultDir: "~/Documents/Obsidian/Vault",
		Tags:     []string{"imported", "daily/%TODAY%"},
	}
	data, _ := json.MarshalIndent(example, "", "  ")
	fmt.Printf("# config file: %s\n", configPath())
	fmt.Println(string(data))
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: obsd [options] <file>
       command | obsd

Save a text file to Obsidian vault with frontmatter.

Options:
  -genconf    Print example config JSON and config file path
  -pre        Wrap content in a fenced code block
  -h          Show this help

Config: %s

The output file is named YYYYMMDD_HHmmss.md based on the source file's
modification timestamp (or current time for stdin), with YAML frontmatter
(title, date, tags).
`, configPath())
}

func run() error {
	// parse flags
	var pre bool
	var fileArgs []string
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-h", "-help", "--help":
			usage()
			return nil
		case "-genconf":
			genConf()
			return nil
		case "-pre":
			pre = true
		default:
			fileArgs = append(fileArgs, arg)
		}
	}

	var (
		content []byte
		title   string
		modTime time.Time
	)

	// determine source: file arg or stdin
	args := fileArgs
	if len(args) == 0 {
		if !isPipe() {
			usage()
			return nil
		}
		// read from stdin
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("cannot read stdin: %w", err)
		}
		if !isTextBytes(data) {
			return fmt.Errorf("stdin contains binary data")
		}
		content = data
		title = "stdin"
		modTime = time.Now()
	} else {
		srcPath := args[0]

		info, err := os.Stat(srcPath)
		if err != nil {
			return fmt.Errorf("cannot stat %s: %w", srcPath, err)
		}

		isText, err := isTextFile(srcPath)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", srcPath, err)
		}
		if !isText {
			return fmt.Errorf("%s is not a text file", srcPath)
		}

		data, err := os.ReadFile(srcPath)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", srcPath, err)
		}
		content = data
		title = filepath.Base(srcPath)
		modTime = info.ModTime()
	}

	// load config
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// build output
	body := string(content)
	if pre {
		fence := codeFence(body)
		body = fence + "\n" + body
		if !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		body += fence
	}
	tags := expandTags(cfg.Tags, time.Now())

	// ensure vault dir exists
	if err := os.MkdirAll(cfg.VaultDir, 0755); err != nil {
		return fmt.Errorf("cannot create vault directory: %w", err)
	}

	// find available filename, bump timestamp by 1s on collision
	ts := modTime
	var outPath string
	for i := 0; i < 10; i++ {
		outName := ts.Format("20060102_150405") + ".md"
		outPath = filepath.Join(cfg.VaultDir, outName)
		if _, err := os.Stat(outPath); os.IsNotExist(err) {
			break
		}
		if i == 9 {
			return fmt.Errorf("cannot find available filename (tried %s ~ %s)",
				modTime.Format("20060102_150405"), ts.Format("20060102_150405"))
		}
		ts = ts.Add(time.Second)
	}

	md := buildMarkdown(title, ts, tags, body)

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
