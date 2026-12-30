package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"wp-fleet/internal/inventory"
	"wp-fleet/internal/maintenance"
)

type diagnosis string

func (d diagnosis) Error() string { return string(d) }
func networkReason(err error) diagnosis {
	var d diagnosis
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var netErr net.Error
	var record tls.RecordHeaderError
	switch {
	case errors.As(err, &d):
		return d
	case errors.As(err, &netErr) && netErr.Timeout():
		return "Przekroczono czas oczekiwania na odpowiedź HTTPS (limit 15 s)."
	case errors.As(err, &dns):
		return "DNS nie zwrócił adresu serwera. Sprawdź domenę i rekordy DNS."
	case errors.As(err, &cert):
		return "TLS odrzucił certyfikat. Sprawdź domenę, termin ważności i łańcuch certyfikatów."
	case errors.As(err, &record):
		return "Nieprawidłowa odpowiedź TLS na porcie 443."
	default:
		return "Brak połączenia HTTPS z VPS. Sprawdź port 443, TLS i zaporę."
	}
}
func responseReason(status int, b []byte, marker string) error {
	if status != 200 {
		hint := "Wymagany status 200."
		if status >= 300 && status < 400 {
			hint = "Przekierowanie. Wpisz końcowy adres HTTPS z uwzględnieniem www i końcowego ukośnika."
		}
		if status == 403 || status == 429 {
			hint = "Sprawdź ograniczenia liczby zapytań i blokadę adresu VPS przez zaporę."
		}
		return diagnosis(fmt.Sprintf("HTTP %d %s. %s", status, http.StatusText(status), hint))
	}
	if !strings.Contains(string(b), marker) {
		return diagnosis(fmt.Sprintf("HTTP 200. Nie znaleziono tekstu kontrolnego w pierwszych %d bajtach HTML (limit 4 MiB). Sprawdź dokładną pisownię w źródle strony bez logowania i bez JavaScript.", len(b)))
	}
	return nil
}
func (j *job) note(line string) {
	j.log += time.Now().UTC().Format("15:04:05 UTC") + "  " + line + "\n"
	if len(j.log) > 12000 {
		tail := j.log[len(j.log)-11000:]
		j.log = "… pominięto początek dziennika …\n" + tail[strings.IndexByte(tail, '\n')+1:]
	}
}
func (j *job) healthCheck() error {
	phase := "przed zmianami"
	if j.touched {
		phase = "po zmianie"
	}
	start := time.Now()
	err := j.health(j.ctx, j.w.Health, j.w.Marker)
	result := "HTTP 200, znaleziono tekst kontrolny"
	if err != nil {
		result = networkReason(err).Error()
	}
	j.note(fmt.Sprintf("GET HTTPS %s (%d ms) · %s", phase, time.Since(start).Milliseconds(), result))
	return err
}

type limitedError struct{ data []byte }

func (b *limitedError) Write(p []byte) (int, error) {
	b.data = append(b.data, p[:min(len(p), 8192-len(b.data))]...)
	return len(p), nil
}

// Only fixed diagnostics and numeric values cross the SSH trust boundary.
// Even a successful WP-CLI process can print credentials or personal data.
var safeOutput = regexp.MustCompile(`^(Success: Updated [0-9]{1,5} of [0-9]{1,5} (plugins?|themes?|translations?)\.|Success: WordPress database already at latest db version [0-9]{1,9}\.|Error: (Error establishing a database connection\.|This does not seem to be a WordPress installation\.|Another update is currently in progress\.|Could not create directory\.|Update failed\.))$`)

func reportOutput(raw []byte) string {
	for _, line := range strings.Split(string(raw), "\n") {
		if safeOutput.MatchString(strings.TrimSpace(line)) {
			return strings.TrimSpace(line)
		}
	}
	for _, reason := range []string{"Permission denied", "Host key verification failed", "Connection refused", "Connection timed out", "No such file or directory", "No space left on device", "command not found", "not found", "Could not resolve host", "Could not create directory", "Allowed memory size", "PHP Fatal error", "PHP Parse error", "Error establishing a database connection", "Download failed", "SSL certificate problem", "cURL error", "Unauthorized", "Forbidden", "Another update is currently in progress", "not a registered wp command", "syntax error", "Access denied", "Operation not permitted", "Read-only file system"} {
		if strings.Contains(string(raw), reason) {
			return reason
		}
	}
	return ""
}
func (j *job) read(command string, timeout time.Duration) ([]byte, error) {
	label := "df / du / wp db query"
	if rest, ok := strings.CutPrefix(command, j.wp()); ok {
		switch {
		case rest == inventory.RefreshCommand():
			label = "wp · odświeżenie inwentaryzacji"
		case strings.HasPrefix(rest, "eval "):
			label = "wp eval · schemat bazy i tłumaczenia"
		default:
			if tail, ok := strings.CutPrefix(command, j.mutationWP()); ok {
				rest = tail
			}
			label = "wp " + rest
		}
	}
	start := time.Now()
	var stderr limitedError
	c := remoteCommand(func(ctx context.Context, s string) *exec.Cmd {
		cmd := j.remote(ctx, s)
		cmd.Stderr = &stderr
		return cmd
	})
	b, err := c.read(j.ctx, command, timeout)
	status := "exit 0"
	if err != nil {
		var exit *exec.ExitError
		status = "błąd uruchomienia SSH"
		if errors.As(err, &exit) {
			status = fmt.Sprintf("exit %d", exit.ExitCode())
		}
		if len(b) >= 2<<20 {
			status = "przekroczono limit odpowiedzi 2 MiB"
		}
		if time.Since(start) >= timeout {
			status = "przekroczono limit czasu"
		}
	}
	line := fmt.Sprintf("%s · %s · %d ms · stdout %d B", label, status, time.Since(start).Milliseconds(), len(b))
	if strings.HasSuffix(label, " version") || strings.HasSuffix(label, "--field=version") {
		if v := strings.TrimSpace(string(b)); len(v) < 60 && maintenance.Version.MatchString(v) {
			line += " · wersja " + v
		}
	} else if strings.Contains(label, " update ") || label == "wp core update-db" || err != nil {
		if info := reportOutput(b); info != "" {
			line += " · " + info
		}
	}
	if len(stderr.data) > 0 {
		info := reportOutput(stderr.data)
		if info == "" {
			info = "pominięto treść spoza bezpiecznej listy"
		}
		line += " · stderr " + info
	}
	j.note(line)
	return b, err
}
