package group

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGroupInspect(t *testing.T) {
	t.Parallel()

	g := NewGroup(
		WithPrefix("demo"),
		WithLimit(4),
		WithPreFunc(func(context.Context) error { return nil }),
		WithAfterFunc(func(context.Context, error) error { return nil }),
		WithTimeout(10*time.Second),
		WithErrorCollector(make(chan error, 1)),
		WithLog,
	)

	g.AddRunner(func() error { return nil }).Key("a").FastFail()
	g.AddRunner(func() error { return nil }).Key("b").Dep("a").SilentFail().WithRetry(2)
	g.AddRunner(func() error { return nil }).Key("c").Dep("a").WeakDep("b").
		WithCondition(func(context.Context, any) bool { return true }).
		WithPreFunc(func(context.Context, any) error { return nil }).
		WithAfterFunc(func(context.Context, any, error) error { return nil }).
		WithRollback(func(context.Context, any, error) error { return nil }).
		WithTimeout(3 * time.Second)

	info := g.Inspect()

	assert.Equal(t, "demo", info.Prefix)
	assert.Equal(t, 4, info.Limit)
	assert.True(t, info.HasPre)
	assert.True(t, info.HasAfter)
	assert.Equal(t, 10*time.Second, info.Timeout)
	assert.True(t, info.HasErrC)
	assert.True(t, info.Log)
	assert.Len(t, info.Nodes, 3)

	assert.Equal(t, NodeInfo{
		Idx:      0,
		Key:      "a",
		FastFail: true,
	}, info.Nodes[0])

	assert.Equal(t, NodeInfo{
		Idx:        1,
		Key:        "b",
		Deps:       []int{0},
		SilentFail: true,
		Retry:      2,
	}, info.Nodes[1])

	assert.Equal(t, NodeInfo{
		Idx:         2,
		Key:         "c",
		Deps:        []int{0},
		WeakDeps:    []int{1},
		HasCond:     true,
		HasPre:      true,
		HasAfter:    true,
		HasRollback: true,
		Timeout:     3 * time.Second,
	}, info.Nodes[2])
}
