package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The deployment mounts /tmp as tmpfs. Secrets never enter the process command line.
func prepareKey(ctx context.Context, key []byte, generate bool) ([]byte, string, [32]byte, error) {
	var zero [32]byte
	fail := errors.New("invalid key")
	dir, err := os.MkdirTemp("", "identity-")
	if err != nil {
		return nil, "", zero, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "identity")
	if generate {
		if err = exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-C", "wp-fleet", "-N", "", "-f", file).Run(); err != nil {
			return nil, "", zero, fail
		}
		key, err = os.ReadFile(file)
		if err != nil {
			return nil, "", zero, err
		}
	} else if len(key) == 0 || len(key) > 65536 || os.WriteFile(file, key, 0600) != nil {
		return nil, "", zero, fail
	}
	raw, err := exec.CommandContext(ctx, "ssh-keygen", "-y", "-P", "", "-f", file).Output()
	parts := strings.Fields(string(raw))
	if err != nil || len(parts) < 2 {
		return nil, "", zero, fail
	}
	switch parts[0] {
	case "ssh-ed25519", "ssh-rsa", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521":
	default:
		return nil, "", zero, fail
	}
	blob, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, "", zero, fail
	}
	return key, parts[0] + " " + parts[1], sha256.Sum256(blob), nil
}

func (a *api) keys(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		w.WriteHeader(423)
		return
	}
	mode := r.URL.Query().Get("mode")
	scope := r.URL.Query().Get("scope")
	buf, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	defer clear(buf)
	if err != nil || (mode != "generate" && mode != "import") || (scope != "default" && scope != "individual") || (mode == "generate" && len(buf) > 0) {
		w.WriteHeader(400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	key, pub, sum, err := prepareKey(ctx, buf, mode == "generate")
	defer clear(key)
	if err != nil {
		w.WriteHeader(422)
		return
	}
	ref, err := a.store.SaveIdentity(key, sum, scope == "default")
	if err != nil {
		w.WriteHeader(500)
		return
	}
	entry := "restrict " + pub + " wp-fleet"
	command := "(umask 077; mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && { grep -Fq -- '" + strings.Fields(pub)[1] + "' ~/.ssh/authorized_keys || printf '\\n%s\\n' '" + entry + "' >> ~/.ssh/authorized_keys; })"
	json.NewEncoder(w).Encode(map[string]string{"ref": ref, "public_key": pub, "fingerprint": "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), "install": command})
}
