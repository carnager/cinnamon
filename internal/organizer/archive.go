package organizer

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ShellLister reads archive indexes with unrar, unzip and 7z. Nothing is
// extracted. Listings are cached until the archive changes.
type ShellLister struct {
	mu    sync.Mutex
	cache map[string]listing
}

type listing struct {
	names []string
	err   error
}

func NewShellLister() *ShellLister { return &ShellLister{cache: map[string]listing{}} }

func (l *ShellLister) List(ctx context.Context, path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano())
	l.mu.Lock()
	cached, ok := l.cache[key]
	l.mu.Unlock()
	if ok {
		return cached.names, cached.err
	}
	names, err := listArchive(ctx, path)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	l.mu.Lock()
	l.cache[key] = listing{names, err}
	l.mu.Unlock()
	return names, err
}

func listArchive(ctx context.Context, path string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch strings.ToLower(filepath.Ext(path)) {
	case ".rar":
		cmd = exec.CommandContext(ctx, "unrar", "lb", "-p-", "--", path)
	case ".zip":
		cmd = exec.CommandContext(ctx, "unzip", "-Z1", "--", path)
	default:
		cmd = exec.CommandContext(ctx, "7z", "l", "-ba", "-slt", "-p-", "--", path)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	sevenZip := cmd.Args[0] == "7z"
	var names []string
	scan := bufio.NewScanner(strings.NewReader(string(out)))
	scan.Buffer(make([]byte, 64*1024), 1024*1024)
	for scan.Scan() {
		line := strings.TrimRight(scan.Text(), "\r")
		if sevenZip {
			if !strings.HasPrefix(line, "Path = ") {
				continue
			}
			line = strings.TrimPrefix(line, "Path = ")
		}
		if line != "" {
			names = append(names, line)
		}
	}
	return names, nil
}
