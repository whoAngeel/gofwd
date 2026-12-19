// Package discovery finds TCP listeners on a remote host.
package discovery

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// portOf extracts the port after the last ':' of a local address.
func portOf(addr string) (forwarding.Port, bool) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return 0, false
	}
	p := forwarding.Port(n)
	if p.Validate() != nil {
		return 0, false
	}
	return p, true
}

// listenerSet dedupes by port, preferring entries with a process name.
type listenerSet map[forwarding.Port]string

func (s listenerSet) add(addr, process string) {
	p, ok := portOf(addr)
	if !ok {
		return
	}
	if cur, seen := s[p]; !seen || (cur == "" && process != "") {
		s[p] = process
	}
}

func (s listenerSet) sorted() []forwarding.Listener {
	out := make([]forwarding.Listener, 0, len(s))
	for p, proc := range s {
		out = append(out, forwarding.Listener{Port: p, Process: proc})
	}
	slices.SortFunc(out, func(a, b forwarding.Listener) int {
		return cmp.Compare(a.Port, b.Port)
	})
	return out
}

// ParseSS parses the output of `ss -tlnpH`.
func ParseSS(out string) []forwarding.Listener {
	set := listenerSet{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		set.add(f[3], ssProcess(line))
	}
	return set.sorted()
}

func ssProcess(line string) string {
	const marker = `users:(("`
	i := strings.Index(line, marker)
	if i < 0 {
		return ""
	}
	rest := line[i+len(marker):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// ParseNetstat parses the output of `netstat -tlnp`.
func ParseNetstat(out string) []forwarding.Listener {
	set := listenerSet{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || !strings.HasPrefix(f[0], "tcp") || f[5] != "LISTEN" {
			continue
		}
		process := ""
		if len(f) >= 7 && f[6] != "-" {
			if _, name, ok := strings.Cut(f[6], "/"); ok {
				process = name
			}
		}
		set.add(f[3], process)
	}
	return set.sorted()
}

// ParseLsof parses the output of `lsof -nP -iTCP -sTCP:LISTEN`.
func ParseLsof(out string) []forwarding.Listener {
	set := listenerSet{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 9 || f[0] == "COMMAND" || f[len(f)-1] != "(LISTEN)" {
			continue
		}
		set.add(f[len(f)-2], f[0])
	}
	return set.sorted()
}
