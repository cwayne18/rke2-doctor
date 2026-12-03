// Package node assembles the checks that need nothing but local read access
// to a node: no Kubernetes API, no network, no credentials.
//
// It exists so that other tools can run exactly the diagnostics rke2-doctor
// runs on a node without linking the cluster-scoped checks, which drag in
// client-go and duplicate what an orchestrator such as rke2-upgrader already
// asks the API server itself. Everything reachable from here depends only on
// the standard library and a YAML parser.
package node

import (
	"github.com/cwayne18/rke2-doctor/pkg/check"
	"github.com/cwayne18/rke2-doctor/pkg/checks/config"
	"github.com/cwayne18/rke2-doctor/pkg/checks/host"
)

// NewRegistry returns a Registry holding every node-local check, in the order
// rke2-doctor reports them.
//
// Each check degrades to a Skip result when the file or directory it inspects
// is absent, so calling this off a node is safe: the result is a report full
// of skips rather than an error or a false alarm.
func NewRegistry() *check.Registry {
	reg := check.NewRegistry()
	reg.Register(
		host.NewKernelModuleCheck(),
		host.NewSysctlCheck(),
		host.NewDiskSpaceCheck(),
		host.NewSwapCheck(),
		host.NewCertExpiryCheck(),
		config.NewLintCheck(),
	)
	return reg
}

// Categories lists the categories the node-local checks report under.
func Categories() []string {
	return []string{"host", "config"}
}
