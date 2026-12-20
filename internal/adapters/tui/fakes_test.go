package tui

import (
	"context"
	"strconv"

	"github.com/whoAngeel/gofwd/internal/app"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

type fakeList struct {
	tunnels []forwarding.Tunnel
	err     error
	calls   int
	lastAll bool
}

func (f *fakeList) Execute(_ context.Context, all bool) ([]forwarding.Tunnel, error) {
	f.calls++
	f.lastAll = all
	return f.tunnels, f.err
}

type upCall struct {
	host    forwarding.Host
	targets []string
}

type fakeUp struct {
	calls []upCall
	err   error
	// keepResults returns the opened targets together with err, like the real
	// use case does on a partial failure.
	keepResults bool
}

func (f *fakeUp) Execute(_ context.Context, h forwarding.Host, targets []string) ([]app.UpResult, error) {
	f.calls = append(f.calls, upCall{host: h, targets: targets})
	if f.err != nil && !f.keepResults {
		return nil, f.err
	}
	results := make([]app.UpResult, 0, len(targets))
	for _, t := range targets {
		n, err := strconv.Atoi(t)
		if err != nil {
			n = 1
		}
		results = append(results, app.UpResult{Mapping: forwarding.PortMapping{
			Host: h, Remote: forwarding.Port(n), Local: forwarding.Port(n),
		}})
	}
	return results, f.err
}

type downCall struct {
	targets []string
	all     bool
}

type fakeDown struct {
	calls []downCall
}

func (f *fakeDown) Execute(_ context.Context, targets []string, all bool) ([]forwarding.PortMapping, error) {
	f.calls = append(f.calls, downCall{targets: targets, all: all})
	return nil, nil
}

type fakeRestore struct {
	calls   int
	results []app.RestoreResult
	err     error
}

func (f *fakeRestore) Execute(context.Context, []forwarding.Host) ([]app.RestoreResult, error) {
	f.calls++
	return f.results, f.err
}

type fakeOpen struct {
	urls []string
}

func (f *fakeOpen) Open(_ context.Context, url string) error {
	f.urls = append(f.urls, url)
	return nil
}

type fakeProfiles struct {
	entries []forwarding.ProfileEntry
}

func (f *fakeProfiles) Execute(context.Context, forwarding.Host) ([]forwarding.ProfileEntry, error) {
	return f.entries, nil
}

type fakeScan struct {
	entries []app.ScanEntry
	err     error
	hosts   []forwarding.Host
}

func (f *fakeScan) Execute(_ context.Context, h forwarding.Host) ([]app.ScanEntry, error) {
	f.hosts = append(f.hosts, h)
	return f.entries, f.err
}

type aliasCall struct {
	target string
	alias  forwarding.Alias
}

type fakeAlias struct {
	calls []aliasCall
	err   error
}

func (f *fakeAlias) Execute(_ context.Context, target string, a forwarding.Alias) (forwarding.PortMapping, error) {
	f.calls = append(f.calls, aliasCall{target: target, alias: a})
	return forwarding.PortMapping{}, f.err
}

type forgetCall struct {
	target string
	force  bool
}

type fakeForget struct {
	calls []forgetCall
	err   error
}

func (f *fakeForget) Execute(_ context.Context, target string, force bool) (forwarding.PortMapping, error) {
	f.calls = append(f.calls, forgetCall{target: target, force: force})
	if f.err != nil {
		return forwarding.PortMapping{}, f.err
	}
	return forwarding.PortMapping{Host: "devvm", Remote: 1, Local: 1}, nil
}

type saveCall struct {
	host    forwarding.Host
	name    forwarding.Profile
	targets []string
}

type fakeProfileSave struct {
	calls []saveCall
	err   error
}

func (f *fakeProfileSave) Execute(_ context.Context, h forwarding.Host, name forwarding.Profile, targets []string) (forwarding.ProfileEntry, error) {
	f.calls = append(f.calls, saveCall{host: h, name: name, targets: targets})
	return forwarding.ProfileEntry{Host: h, Name: name}, f.err
}

// fakes bundles every fake with the Deps built from them.
type fakes struct {
	alias       *fakeAlias
	forget      *fakeForget
	profileSave *fakeProfileSave

	list     *fakeList
	up       *fakeUp
	down     *fakeDown
	restore  *fakeRestore
	open     *fakeOpen
	profiles *fakeProfiles
	scan     *fakeScan
}

func newFakes() *fakes {
	return &fakes{
		alias:       &fakeAlias{},
		forget:      &fakeForget{},
		profileSave: &fakeProfileSave{},
		list:        &fakeList{},
		up:          &fakeUp{},
		down:        &fakeDown{},
		restore:     &fakeRestore{},
		open:        &fakeOpen{},
		profiles:    &fakeProfiles{},
		scan:        &fakeScan{},
	}
}

func (f *fakes) deps() Deps {
	return Deps{
		List: f.list, Up: f.up, Down: f.down, Restore: f.restore, Open: f.open,
		ProfileList: f.profiles, Scan: f.scan, Alias: f.alias, Forget: f.forget, ProfileSave: f.profileSave,
		LogPath: "/home/tester/.local/state/gofwd/ssh.log",
		Version: "v9.9.9",
	}
}
