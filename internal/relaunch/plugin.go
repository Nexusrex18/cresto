package relaunch

import (
	"os/exec"

	"github.com/Nexusrex18/cresto/internal/types"
)

type Plugin interface {
	PluginID() string
	Matches(exe string, argv []string) bool
	BuildCommand(entry *types.AppEntry) (*exec.Cmd, error)
	RecoveryExpectation() string
	Fidelity() types.Fidelity
}

type Registry struct {
	plugins []Plugin
}

func NewDefaultRegistry() *Registry {
	r := &Registry{}
	r.Register(&VSCodePlugin{})
	r.Register(&BrowserPlugin{})
	r.Register(&ElectronPlugin{})
	// GenericPlugin is the catch-all — returned by Find() when nothing else matches
	return r
}

func (r *Registry) Register(p Plugin) {
	r.plugins = append(r.plugins, p)
}

func (r *Registry) Find(exe string, argv []string) Plugin {
	for _, p := range r.plugins {
		if p.Matches(exe, argv) {
			return p
		}
	}
	return &GenericPlugin{}
}
