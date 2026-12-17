package group

import (
	"slices"
	"time"
)

// Inspector provides read-only structural metadata of a DAG group
type Inspector interface {
	Inspect() GraphInfo
}

// GraphInfo is a read-only snapshot of a Group's configuration and topology
type GraphInfo struct {
	Prefix   string
	Limit    int
	HasPre   bool
	HasAfter bool
	Timeout  time.Duration
	HasErrC  bool
	Log      bool
	Nodes    []NodeInfo
}

// NodeInfo is a read-only snapshot of a node's configuration and dependencies
type NodeInfo struct {
	Idx         int
	Key         any
	Deps        []int // strong dependency node indices
	WeakDeps    []int // weak dependency node indices
	FastFail    bool
	SilentFail  bool
	Retry       int
	HasCond     bool
	HasPre      bool
	HasAfter    bool
	HasRollback bool
	Timeout     time.Duration
}

// Inspect returns a read-only snapshot of the group's topology and options
func (g *Group) Inspect() GraphInfo {
	nodes := make([]NodeInfo, len(g.nodes))
	for i, n := range g.nodes {
		var deps, weakDeps []int
		for _, depIdx := range n.deps {
			if slices.Contains(g.nodes[depIdx].weakTo, n.idx) {
				weakDeps = append(weakDeps, depIdx)
			} else {
				deps = append(deps, depIdx)
			}
		}
		nodes[i] = NodeInfo{
			Idx:         n.idx,
			Key:         n.key,
			Deps:        deps,
			WeakDeps:    weakDeps,
			FastFail:    n.ff,
			SilentFail:  n.sf,
			Retry:       n.retry,
			HasCond:     n.cond != nil,
			HasPre:      n.pre != nil,
			HasAfter:    n.after != nil,
			HasRollback: n.rollback != nil,
			Timeout:     n.timeout,
		}
	}
	return GraphInfo{
		Prefix:   g.prefix,
		Limit:    g.limit,
		HasPre:   g.pre != nil,
		HasAfter: g.after != nil,
		Timeout:  g.timeout,
		HasErrC:  g.ErrC != nil,
		Log:      g.log,
		Nodes:    nodes,
	}
}
