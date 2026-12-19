package discovery_test

import (
	"slices"
	"testing"

	"github.com/whoAngeel/gofwd/internal/discovery"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

type listener = forwarding.Listener

// parseCase is a table row shared by the three parser tests.
type parseCase struct {
	name string
	in   string
	want []listener
}

func runParseCases(t *testing.T, parse func(string) []listener, tests []parseCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := parse(tc.in)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("parse() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseSS(t *testing.T) {
	t.Parallel()

	const realistic = `LISTEN 0      4096         0.0.0.0:22         0.0.0.0:*    users:(("sshd",pid=800,fd=3))
LISTEN 0      511          0.0.0.0:8080       0.0.0.0:*    users:(("node",pid=1234,fd=19))
LISTEN 0      4096            [::]:22            [::]:*
LISTEN 0      128            [::1]:5432         [::]:*     users:(("postgres",pid=900,fd=5))
LISTEN 0      128        127.0.0.1:5432      0.0.0.0:*
LISTEN 0      4096               *:3000            *:*     users:(("bun",pid=77,fd=8))
LISTEN 0      128             [::]:9000            [::]:*
LISTEN 0      128          0.0.0.0:9000       0.0.0.0:*    users:(("app",pid=5,fd=4))
`
	const noisy = "State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process\n" +
		"this is not a listener\n" +
		"\n" +
		"a b c d:xyz\n" +
		"LISTEN 0 1 0.0.0.0:99999 0.0.0.0:*\n" +
		"LISTEN 0 1 0.0.0.0:0 0.0.0.0:*\n" +
		"LISTEN 0 1 nocolon 0.0.0.0:*\n" +
		"LISTEN 0 128 127.0.0.1:631 0.0.0.0:*\n"
	const unsorted = "LISTEN 0 1 0.0.0.0:9000 0.0.0.0:*\n" +
		"LISTEN 0 1 0.0.0.0:80 0.0.0.0:*\n" +
		"LISTEN 0 1 0.0.0.0:443 0.0.0.0:*\n"

	runParseCases(t, discovery.ParseSS, []parseCase{
		{"realistic multi-line output", realistic, []listener{
			{Port: 22, Process: "sshd"},
			{Port: 3000, Process: "bun"},
			{Port: 5432, Process: "postgres"},
			{Port: 8080, Process: "node"},
			{Port: 9000, Process: "app"},
		}},
		{"header and garbage lines are skipped", noisy, []listener{{Port: 631}}},
		{"unterminated process name yields no process", `LISTEN 0 128 0.0.0.0:80 0.0.0.0:* users:(("nginx`, []listener{{Port: 80}}},
		{"output is sorted by port", unsorted, []listener{{Port: 80}, {Port: 443}, {Port: 9000}}},
		{"empty input", "", nil},
	})
}

func TestParseNetstat(t *testing.T) {
	t.Parallel()

	const realistic = `Active Internet connections (only servers)
Proto Recv-Q Send-Q Local Address           Foreign Address         State       PID/Program name
tcp        0      0 0.0.0.0:22              0.0.0.0:*               LISTEN      800/sshd
tcp        0      0 127.0.0.1:5432          0.0.0.0:*               LISTEN      -
tcp6       0      0 :::22                   :::*                    LISTEN      800/sshd
tcp6       0      0 ::1:5432                :::*                    LISTEN      900/postgres
tcp6       0      0 :::8080                 :::*                    LISTEN      -
tcp        0      0 10.0.0.1:443            10.0.0.2:5555           ESTABLISHED 1/x
udp        0      0 0.0.0.0:68              0.0.0.0:*                           -
`
	const noPID = "tcp        0      0 0.0.0.0:3000            0.0.0.0:*               LISTEN\n" +
		"tcp        0      0 0.0.0.0:2000            0.0.0.0:*               LISTEN\n"
	const noisy = "tcp 0 0 0.0.0.0:80 0.0.0.0:* TIME_WAIT -\n" +
		"garbage\n" +
		"tcp 0 0 0.0.0.0:abc 0.0.0.0:* LISTEN -\n" +
		"tcp 0 0 0.0.0.0:70000 0.0.0.0:* LISTEN -\n"

	runParseCases(t, discovery.ParseNetstat, []parseCase{
		{"realistic multi-line output", realistic, []listener{
			{Port: 22, Process: "sshd"},
			{Port: 5432, Process: "postgres"},
			{Port: 8080},
		}},
		{"without PID column (non-root)", noPID, []listener{{Port: 2000}, {Port: 3000}}},
		{"garbage and non listening lines are skipped", noisy, nil},
		{"empty input", "", nil},
	})
}

func TestParseLsof(t *testing.T) {
	t.Parallel()

	const realistic = `COMMAND   PID USER   FD   TYPE DEVICE SIZE/OFF NODE NAME
sshd      800 root    3u  IPv4  12345      0t0  TCP *:22 (LISTEN)
sshd      800 root    4u  IPv6  12346      0t0  TCP *:22 (LISTEN)
node     1234  app   19u  IPv4  22222      0t0  TCP 127.0.0.1:8080 (LISTEN)
node     1234  app   20u  IPv6  22223      0t0  TCP [::1]:8080 (LISTEN)
postgres  900   pg    5u  IPv6  33333      0t0  TCP [::1]:5432 (LISTEN)
node     1234  app   21u  IPv4  44444      0t0  TCP 10.0.0.1:3000->10.0.0.2:5555 (ESTABLISHED)
`
	const noisy = "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"garbage line\n" +
		"x 1 u 1u IPv4 1 0t0 TCP *:abc (LISTEN)\n"

	runParseCases(t, discovery.ParseLsof, []parseCase{
		{"realistic multi-line output", realistic, []listener{
			{Port: 22, Process: "sshd"},
			{Port: 5432, Process: "postgres"},
			{Port: 8080, Process: "node"},
		}},
		{"header and garbage lines are skipped", noisy, nil},
		{"empty input", "", nil},
	})
}
