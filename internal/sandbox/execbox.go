package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"

	"github.com/akynte/boundedcode/internal/execbox"
)

// Execbox runs commands under execbox containment: on Linux, Bubblewrap
// gives each command its own mount, pid, network and uts namespaces, with
// the filesystem confined to the project and the network confined by an
// allowlisting proxy reached over a Unix socket (the bridge). Host-side
// Unix sockets are tunneled into the sandbox's network namespace, so a
// contained worker reaches host services (its gateway) without a TCP hole.
//
// It fails closed: Command errors while the box is not strongly contained
// and the configuration did not choose the weaker backend, so a missing
// bwrap is an error, never a silent fallback to the host. Pass
// sandbox.kind "none" for explicit host execution (dev) or configure a
// docker image.
type Execbox struct {
	// Box confines commands to a workspace. The runtime's Open builds it
	// (only there is the workspace, and with it the visible paths, known);
	// a set Box is used as is. A nil Box fails Command and Isolated.
	Box *execbox.Box
	// AllowHosts may always be reached through the network proxy, beyond
	// the project's own registries.
	AllowHosts []string
	// Registries grants the project's package registries (the ecosystems
	// found in the project and the managers they run).
	Registries bool
	// ReadPaths are further host paths the command may read.
	ReadPaths []string
	// WritePaths are further host paths the command may write.
	WritePaths []string
}

// Name implements Sandbox.
func (e Execbox) Name() string { return "execbox" }

// Isolated implements Sandbox.
func (e Execbox) Isolated() bool {
	return e.Box != nil && e.Box.Report().Level == execbox.LevelStrong
}

// Command implements Sandbox. The sandbox Spec carries the extra context
// execbox needs (proxy hosts, the gateway tunnel, network audit); Mounts
// are forwarded as the caller's explicit visibility requests (a task
// environment's venv, a dependency directory the worktree needs), while
// Scratch is not: execbox derives caches from the box's cache and tool
// directories.
func (e Execbox) Command(ctx context.Context, s Spec) (*exec.Cmd, error) {
	box := e.Box
	if box == nil {
		// Build a box for the command's workspace: the runtime's Open builds
		// the worker's box (it knows the worker's extra paths); other callers
		// — verification, direct commands — get one here.
		if s.Workdir == "" {
			return nil, errors.New("execbox: command has no workdir and no box")
		}
		box = execbox.New(s.Workdir, execbox.Config{
			Network:    execbox.NetProxy,
			AllowHosts: e.AllowHosts,
			Registries: e.Registries,
			ReadPaths:  e.ReadPaths,
			WritePaths: e.WritePaths,
		})
	}
	rep := box.Report()
	if rep.Level != execbox.LevelStrong && !rep.ByConfig {
		return nil, fmt.Errorf("execbox: containment is %q (%v); pass --unsafe-no-sandbox for host execution, set sandbox.backend, or configure a docker image", rep.Level, rep.Missing)
	}
	mounts := make([]execbox.Mount, 0, len(s.Mounts))
	for _, m := range s.Mounts {
		mounts = append(mounts, execbox.Mount{Host: m.Host, Target: m.Target, ReadOnly: m.ReadOnly})
	}
	es := execbox.Spec{
		Argv:   s.Argv,
		Dir:    s.Workdir,
		Hosts:  s.Hosts,
		OnNet:  s.OnNet,
		Mounts: mounts,
	}
	if s.Tunnel != nil {
		es.Tunnels = []execbox.Tunnel{{Socket: s.Tunnel.Socket, Port: s.Tunnel.Port}}
	}
	if len(s.Env) > 0 {
		keys := make([]string, 0, len(s.Env))
		for k := range s.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys) // deterministic order across runs
		for _, k := range keys {
			es.Env = append(es.Env, k+"="+s.Env[k])
		}
	}
	c, err := box.Command(ctx, es)
	if err != nil {
		return nil, err
	}
	return c.Cmd, nil
}
