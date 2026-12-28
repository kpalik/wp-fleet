// Isolated integration driver. Fixed lab aliases, paths and commands only.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"wp-fleet/internal/backup"
	"wp-fleet/internal/catalog"
	"wp-fleet/internal/inventory"
)

const dump = "cd /var/www/html && wp db export - --skip-comments --order-by-primary --single-transaction --quick --quiet"
const probe = "set -e; cd /var/www/html; df -B1 --output=avail . | tail -1; du --apparent-size -sb . | cut -f1; wp db query 'SELECT COALESCE(SUM(data_length+index_length),0) FROM information_schema.tables WHERE table_schema=DATABASE()' --skip-column-names"

func ssh(ctx context.Context, remote string) *exec.Cmd {
	return exec.CommandContext(ctx, "ssh", "-F", "/tmp/config", "source", remote)
}

// A completed stdout stream is successful only after the remote exit status.
type stream struct {
	ctx    context.Context
	remote string
	r      io.ReadCloser
	cmd    *exec.Cmd
	done   bool
}

func (s *stream) Read(p []byte) (int, error) {
	if s.done {
		return 0, io.EOF
	}
	if s.cmd == nil {
		s.cmd = ssh(s.ctx, s.remote)
		var err error
		s.r, err = s.cmd.StdoutPipe()
		if err != nil {
			return 0, err
		}
		if err = s.cmd.Start(); err != nil {
			return 0, err
		}
	}
	n, err := s.r.Read(p)
	if err == io.EOF {
		s.done = true
		if e := s.cmd.Wait(); e != nil {
			return n, fmt.Errorf("SSH exit: %w", e)
		}
	}
	return n, err
}

func (s *stream) close() {
	if !s.done && s.cmd != nil && s.cmd.Process != nil {
		s.r.Close()
		s.cmd.Process.Kill()
		s.cmd.Wait()
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if os.Getenv("LAB_DISCOVER") == "1" {
		run := func(cmd string) ([]byte, error) { return ssh(ctx, cmd).Output() }
		sites, err := inventory.Find(run, "/var/www")
		if err != nil || len(sites) != 1 {
			return errors.New("discovery failed")
		}
		if err = inventory.Read(run, &sites[0], []string{"wp"}); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(sites)
	}
	vol := backup.Volume{Dir: "/backups", ID: "test", Reserve: 64 << 20}
	free, err := vol.Free()
	if err != nil {
		return err
	}
	raw, err := ssh(ctx, probe).Output()
	if err != nil {
		return fmt.Errorf("capacity probe: %w", err)
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 3 {
		return errors.New("invalid capacity response")
	}
	var numbers [3]uint64
	for i, v := range fields {
		n, e := strconv.ParseUint(v, 10, 50)
		if e != nil {
			return e
		}
		numbers[i] = n
	}
	// Lab estimate only. SQL text and tar sizes can differ from database sizes.
	c := backup.Capacity{SourceFree: numbers[0], SourceReserve: 64 << 20, DestinationFree: free, DestinationReserve: vol.Reserve, Estimate: numbers[1] + 3*numbers[2] + (32 << 20)}
	if err = c.Check(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "source_available=%d files=%d database_estimate=%d target_available=%d\n", numbers[0], numbers[1], numbers[2], free)
	name := os.Getenv("LAB_PROFILE")
	if name == "" {
		name = "auto"
	}
	profile, ok := catalog.Resolve(name, "classic")
	if !ok {
		return errors.New("invalid lab profile")
	}
	fileCmd := "cd /var/www/html && tar cf - --"
	pack := backup.Archive
	for _, p := range profile.Paths {
		fileCmd += " '" + strings.ReplaceAll(p, "'", "'\\''") + "'"
	}
	if profile.Name == "uploads" {
		fileCmd = "cd /var/www/html/wp-content/uploads && tar cf - ."
		pack = backup.ArchiveUploads
	}
	if os.Getenv("LAB_FAIL_SSH") == "1" {
		fileCmd = "cd /var/www/html && tar cf - index.php; exit 42"
	}
	sql := &stream{ctx: ctx, remote: dump}
	tree := &stream{ctx: ctx, remote: fileCmd}
	defer sql.close()
	defer tree.close()
	obj, err := vol.Save(c.Estimate, func(w io.Writer) error {
		age := exec.CommandContext(ctx, "age", "-R", "/tmp/recipient")
		age.Stdout = w
		pipe, e := age.StdinPipe()
		if e != nil {
			return e
		}
		if e = age.Start(); e != nil {
			return e
		}
		archiveErr := pack(pipe, sql, tree)
		closeErr := pipe.Close()
		ageErr := age.Wait()
		return errors.Join(archiveErr, closeErr, ageErr)
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(obj)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
