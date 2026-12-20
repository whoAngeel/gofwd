//go:build integration

package sshexec_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/whoAngeel/gofwd/internal/adapters/sshexec"
	"github.com/whoAngeel/gofwd/internal/discovery"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

const testTimeout = 30 * time.Second

// lookTool finds a binary on PATH or in /usr/sbin, skipping the test if absent.
func lookTool(t *testing.T, name string) string {
	t.Helper()
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if p := filepath.Join("/usr/sbin", name); fileExists(p) {
		return p
	}
	t.Skipf("%s not found", name)
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	return port
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}

// startSSHD launches an unprivileged sshd on a free loopback port and returns
// the path of an ssh_config that reaches it as host "gofwd-test".
func startSSHD(t *testing.T) (string, forwarding.Host) {
	t.Helper()
	sshd := lookTool(t, "sshd")
	keygen := lookTool(t, "ssh-keygen")
	lookTool(t, "ssh")

	cur, err := user.Current()
	if err != nil {
		t.Fatalf("current user: %v", err)
	}

	dir := t.TempDir()
	hostKey := filepath.Join(dir, "host_key")
	userKey := filepath.Join(dir, "user_key")
	run(t, keygen, "-q", "-t", "ed25519", "-N", "", "-f", hostKey)
	run(t, keygen, "-q", "-t", "ed25519", "-N", "", "-f", userKey)

	authKeys := filepath.Join(dir, "authorized_keys")
	pub, err := os.ReadFile(userKey + ".pub")
	if err != nil {
		t.Fatalf("reading public key: %v", err)
	}
	if err := os.WriteFile(authKeys, pub, 0o600); err != nil {
		t.Fatalf("writing authorized_keys: %v", err)
	}

	port := freePort(t)
	sshdCfg := fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
AuthorizedKeysFile %s
PidFile %s
StrictModes no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AllowTcpForwarding yes
LogLevel ERROR
`, port, hostKey, authKeys, filepath.Join(dir, "sshd.pid"))
	sshdCfgPath := filepath.Join(dir, "sshd_config")
	if err := os.WriteFile(sshdCfgPath, []byte(sshdCfg), 0o600); err != nil {
		t.Fatalf("writing sshd_config: %v", err)
	}

	var sshdOut bytes.Buffer
	cmd := exec.Command(sshd, "-D", "-e", "-f", sshdCfgPath)
	cmd.Stderr = &sshdOut
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting sshd: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("sshd output:\n%s", sshdOut.String())
		}
	})

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sshd did not start listening on %s: %v\nsshd output:\n%s", addr, err, sshdOut.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	sshCfg := fmt.Sprintf(`Host gofwd-test
  HostName 127.0.0.1
  Port %d
  User %s
  IdentityFile %s
  IdentitiesOnly yes
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
  BatchMode yes
`, port, cur.Username, userKey)
	sshCfgPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(sshCfgPath, []byte(sshCfg), 0o600); err != nil {
		t.Fatalf("writing ssh_config: %v", err)
	}
	return sshCfgPath, "gofwd-test"
}

// newClient returns a Client wired to a fresh sshd. Unix socket paths are
// length limited, so the socket dir is not under t.TempDir().
func newClient(t *testing.T) (*sshexec.Client, forwarding.Host) {
	t.Helper()
	cfgPath, host := startSSHD(t)

	sockDir, err := os.MkdirTemp("", "gfw")
	if err != nil {
		t.Fatalf("creating socket dir: %v", err)
	}
	// os.Stderr must be an *os.File: the backgrounded -f master inherits it,
	// and a buffer would make Wait hang.
	c := sshexec.New(sockDir, nil, os.Stderr, sshexec.WithSSHArgs("-F", cfgPath))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
		defer cancel()
		if err := c.Shutdown(ctx, host); err != nil {
			t.Logf("shutdown: %v", err)
		}
		_ = os.RemoveAll(sockDir)
	})
	return c, host
}

// startEcho starts a TCP echo server and returns its port.
func startEcho(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("echo listen: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { _ = conn.Close() }()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	return ln.Addr().(*net.TCPAddr).Port
}

func TestRun(t *testing.T) {
	c, host := newClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	out, err := c.Run(ctx, host, "echo hello")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "hello\n" {
		t.Fatalf("Run output = %q, want %q", out, "hello\n")
	}
}

func TestForwardLifecycle(t *testing.T) {
	c, host := newClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	alive, err := c.Alive(ctx, host)
	if err != nil {
		t.Fatalf("Alive before: %v", err)
	}
	if alive {
		t.Fatal("Alive before Forward = true, want false")
	}

	echoPort := startEcho(t)
	localPort := freePort(t)
	m := forwarding.PortMapping{
		Host:   host,
		Remote: forwarding.Port(echoPort),
		Local:  forwarding.Port(localPort),
	}
	if err := c.Forward(ctx, m); err != nil {
		t.Fatalf("Forward: %v", err)
	}

	alive, err = c.Alive(ctx, host)
	if err != nil {
		t.Fatalf("Alive after Forward: %v", err)
	}
	if !alive {
		t.Fatal("Alive after Forward = false, want true")
	}

	localAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort))
	conn, err := net.DialTimeout("tcp", localAddr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial forwarded port: %v", err)
	}
	msg := []byte("ping")
	if _, err := conn.Write(msg); err != nil {
		_ = conn.Close()
		t.Fatalf("write: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = conn.Close()
		t.Fatalf("set deadline: %v", err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		_ = conn.Close()
		t.Fatalf("read echo: %v", err)
	}
	_ = conn.Close()
	if !bytes.Equal(buf, msg) {
		t.Fatalf("echo = %q, want %q", buf, msg)
	}

	if err := c.Cancel(ctx, m); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", localAddr, 500*time.Millisecond)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("local port still accepts connections after Cancel")
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := c.Shutdown(ctx, host); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	alive, err = c.Alive(ctx, host)
	if err != nil {
		t.Fatalf("Alive after Shutdown: %v", err)
	}
	if alive {
		t.Fatal("Alive after Shutdown = true, want false")
	}
}

func TestScanFindsListener(t *testing.T) {
	found := false
	for _, tool := range []string{"ss", "netstat", "lsof"} {
		if _, err := exec.LookPath(tool); err == nil {
			found = true
			break
		}
	}
	if !found {
		t.Skip("none of ss, netstat, lsof available")
	}

	c, host := newClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	echoPort := startEcho(t)
	listeners, err := discovery.NewScanner(c).Scan(ctx, host)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	for _, l := range listeners {
		if int(l.Port) == echoPort {
			return
		}
	}
	t.Fatalf("echo port %d not found in %v", echoPort, listeners)
}
