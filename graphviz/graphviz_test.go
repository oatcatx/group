package graphviz_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	os_exec "os/exec"
	"testing"
	"time"

	gv "github.com/goccy/go-graphviz"
	"github.com/goccy/go-graphviz/cgraph"
	"github.com/oatcatx/group"
	"github.com/oatcatx/group/graphviz"
	"github.com/stretchr/testify/assert"
)

func TestGraphRendering(t *testing.T) {
	t.Parallel()

	t.Run("render graph", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").Group

		var buf bytes.Buffer
		err := graphviz.Render(context.Background(), g, &graphviz.Options{Format: gv.SVG}, &buf)
		assert.Nil(t, err)
		assert.NotEmpty(t, buf.Bytes())
		assert.Contains(t, buf.String(), "svg")
	})

	t.Run("render graph image", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").
			AddRunner(func() error { return nil }).Key("c").Dep("a").
			AddRunner(func() error { return nil }).Key("d").Dep("b", "c").Group

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("render graph to file", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").
			AddRunner(func() error { return nil }).Key("c").Dep("a").
			AddRunner(func() error { return nil }).Key("d").Dep("b", "c").Group

		tmpFile := t.TempDir() + "/test_graph.png"
		err := graphviz.RenderToFile(context.Background(), g, nil, tmpFile)
		assert.Nil(t, err)

		_, err = os.Stat(tmpFile)
		assert.Nil(t, err)
	})

	t.Run("DOT format output", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").
			AddRunner(func() error { return nil }).Key("c").Dep("a").Group

		dot, err := graphviz.DOT(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.Contains(t, dot, "a -> b")
		assert.Contains(t, dot, "a -> c")
	})

	t.Run("custom graph options", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("start").
			AddRunner(func() error { return nil }).Key("process").Dep("start").
			AddRunner(func() error { return nil }).Key("end").Dep("process").Group

		opts := &graphviz.Options{
			Title:     "My Graph",
			Format:    gv.SVG,
			RankDir:   gv.LRRank,
			NodeShape: cgraph.EllipseShape,
			NodeColor: "#2ECC71",
			EdgeColor: "#E74C3C",
		}

		img, err := graphviz.RenderImage(context.Background(), g, opts)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.Equal(t, gv.SVG, opts.Format) // ensure caller options are not mutated
		assert.NoError(t, verifyImage(img))
	})
}

func TestGroupGraph(t *testing.T) {
	t.Run("basic graph generation", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").
			AddRunner(func() error { return nil }).Key("c").Dep("a").
			AddRunner(func() error { return nil }).Key("d").Dep("b", "c").Group

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("graph with weak dependencies", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }).Key("a").
			AddRunner(func() error { return nil }).Key("b").Dep("a").
			AddRunner(func() error { return nil }).Key("c").WeakDep("a").
			AddRunner(func() error { return nil }).Key("d").Dep("b", "c").Group

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("empty group", func(t *testing.T) {
		g := group.NewGroup()

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img) // still produces valid empty graph
		assert.NoError(t, verifyImage(img))
	})

	t.Run("anonymous nodes", func(t *testing.T) {
		g := group.NewGroup().
			AddRunner(func() error { return nil }). // anonymous
			AddRunner(func() error { return nil }).Key("named").Group

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})
}

func TestGroupGraphWithAllFeatures(t *testing.T) {
	g := group.NewGroup(
		group.WithPrefix("FullFeaturedGroup"),
		group.WithLimit(3),
		group.WithPreFunc(func(context.Context) error { return nil }),
		group.WithAfterFunc(func(context.Context, error) error { return nil }),
		group.WithTimeout(30*time.Second),
		group.WithErrorCollector(make(chan error)),
		group.WithLog,
	)

	// Node A: basic node
	g.AddRunner(func() error { return nil }).Key("A")

	// Node B: with retry
	g.AddRunner(func() error { return nil }).
		Key("B").
		Dep("A").
		WithRetry(3)

	// Node C: with pre/after interceptors and timeout
	g.AddRunner(func() error { return nil }).
		Key("C").
		Dep("A").
		WithPreFunc(func(context.Context, any) error { return nil }).
		WithAfterFunc(func(context.Context, any, error) error { return nil }).
		WithTimeout(5 * time.Second)

	// Node D: silent-fail
	g.AddRunner(func() error { return nil }).
		Key("D").
		Dep("A").
		SilentFail()

	// Node E: fast-fail with rollback
	g.AddRunner(func() error { return nil }).
		Key("E").
		Dep("B").
		FastFail().
		WithRollback(func(context.Context, any, error) error { return nil })

	// Node F: weak dependency with all features
	g.AddRunner(func() error { return nil }).
		Key("F").
		WeakDep("C").
		WithRetry(2).
		WithPreFunc(func(context.Context, any) error { return nil }).
		WithAfterFunc(func(context.Context, any, error) error { return nil }).
		WithRollback(func(context.Context, any, error) error { return nil }).
		WithTimeout(10 * time.Second)

	// Node G: fast-fail & silent-fail / silent-fast-fail
	g.AddRunner(func() error { return nil }).
		Key("G").
		Dep("D").
		FastFail().
		SilentFail()

	// Node H: multiple dependencies with fast-fail
	g.AddRunner(func() error { return nil }).
		Key("H").
		Dep("E", "F").
		FastFail().
		WithRetry(1).
		WithTimeout(15 * time.Second)

	// Node I: multiple dependencies final node
	g.AddRunner(func() error { return nil }).
		Key("I").
		Dep("G", "H").
		WeakDep("B", "C")

	img, err := graphviz.RenderImage(context.Background(), g, nil)
	assert.Nil(t, err)
	assert.NotNil(t, img)
	assert.NoError(t, verifyImage(img))

	// dot graphviz url
	url, err := graphviz.URL(context.Background(), g, nil)
	assert.Nil(t, err)
	assert.Contains(t, url, "https://dreampuf.github.io/GraphvizOnline/#")
	if os.Getenv("OPEN_GRAPH") == "1" {
		assert.NoError(t, os_exec.Command("open", url).Start())
	}
}

func TestComplexGraphDependencies(t *testing.T) {
	t.Run("diamond pattern with multiple layers", func(t *testing.T) {
		g := group.NewGroup(group.WithPrefix("DiamondPattern"))

		g.AddRunner(func() error { return nil }).Key("A")

		g.AddRunner(func() error { return nil }).Key("B").Dep("A")
		g.AddRunner(func() error { return nil }).Key("C").Dep("A")
		g.AddRunner(func() error { return nil }).Key("D").Dep("A")

		g.AddRunner(func() error { return nil }).Key("E").Dep("B")
		g.AddRunner(func() error { return nil }).Key("F").Dep("B")
		g.AddRunner(func() error { return nil }).Key("G").Dep("B", "C")
		g.AddRunner(func() error { return nil }).Key("H").Dep("C", "D")
		g.AddRunner(func() error { return nil }).Key("I").Dep("D")
		g.AddRunner(func() error { return nil }).Key("J").Dep("D")

		g.AddRunner(func() error { return nil }).Key("K").Dep("E", "F", "G")
		g.AddRunner(func() error { return nil }).Key("L").Dep("G", "H")
		g.AddRunner(func() error { return nil }).Key("M").Dep("J")

		g.AddRunner(func() error { return nil }).Key("N").Dep("K", "L", "M")

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("mixed strong and weak dependencies web", func(t *testing.T) {
		g := group.NewGroup(group.WithPrefix("MixedDependencyWeb"))

		g.AddRunner(func() error { return nil }).Key("A")
		g.AddRunner(func() error { return nil }).Key("B").Dep("A")
		g.AddRunner(func() error { return nil }).Key("C").Dep("B")

		g.AddRunner(func() error { return nil }).Key("D").Dep("A").WeakDep("B")
		g.AddRunner(func() error { return nil }).Key("E").Dep("B")
		g.AddRunner(func() error { return nil }).Key("F").Dep("C").WeakDep("E")

		g.AddRunner(func() error { return nil }).Key("G").Dep("D")
		g.AddRunner(func() error { return nil }).Key("H").Dep("E").WeakDep("F", "G")
		g.AddRunner(func() error { return nil }).Key("I").Dep("F").Node("H").Dep("I")

		g.AddRunner(func() error { return nil }).Key("J").Dep("G", "H", "I")

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("parallel pipelines with cross dependencies", func(t *testing.T) {
		g := group.NewGroup(group.WithPrefix("ParallelPipelines"), group.WithLimit(5))

		// Pipeline 1
		g.AddRunner(func() error { return nil }).Key("A1")
		g.AddRunner(func() error { return nil }).Key("B1").Dep("A1").FastFail()
		g.AddRunner(func() error { return nil }).Key("C1").Dep("B1").WithRetry(2)
		g.AddRunner(func() error { return nil }).Key("D1").Dep("C1").WithTimeout(5 * time.Second)

		// Pipeline 2
		g.AddRunner(func() error { return nil }).Key("A2")
		g.AddRunner(func() error { return nil }).Key("B2").Dep("A2").FastFail()
		g.AddRunner(func() error { return nil }).Key("C2").Dep("B2", "B1").WithRetry(2)
		g.AddRunner(func() error { return nil }).Key("D2").Dep("C2", "C1").WithTimeout(5 * time.Second)

		// Pipeline 3
		g.AddRunner(func() error { return nil }).Key("A3")
		g.AddRunner(func() error { return nil }).Key("B3").Dep("A3").FastFail()
		g.AddRunner(func() error { return nil }).Key("C3").Dep("B3", "B2").WithRetry(2)
		g.AddRunner(func() error { return nil }).Key("D3").Dep("C3", "C2").WithTimeout(5 * time.Second)

		// Final aggregator
		g.AddRunner(func() error { return nil }).Key("E").Dep("D1", "D2", "D3").
			FastFail().WithRetry(1).
			WithRollback(func(context.Context, any, error) error { return nil })

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})

	t.Run("fan-out fan-in pattern", func(t *testing.T) {
		g := group.NewGroup(group.WithPrefix("FanOutFanIn"), group.WithLimit(20))

		g.AddRunner(func() error { return nil }).Key("Source")

		workerCount := 10
		workerKeys := make([]any, workerCount)
		for i := range workerCount {
			key := fmt.Sprintf("Worker%d", i)
			workerKeys[i] = key
			g.AddRunner(func() error { return nil }).Key(key).Dep("Source").
				WithRetry(1).WithTimeout(5 * time.Second)
		}

		g.AddRunner(func() error { return nil }).Key("Aggregator").Dep(workerKeys...).
			WithTimeout(30 * time.Second).FastFail()

		g.AddRunner(func() error { return nil }).Key("Sink").Dep("Aggregator").
			WithRollback(func(context.Context, any, error) error { return nil })

		img, err := graphviz.RenderImage(context.Background(), g, nil)
		assert.Nil(t, err)
		assert.NotNil(t, img)
		assert.NoError(t, verifyImage(img))
	})
}

func verifyImage(img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	if os.Getenv("OPEN_GRAPH") != "1" {
		return nil
	}
	f, err := os.CreateTemp("", "img-*.png")
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(buf.Bytes()); err != nil {
		return err
	}
	return os_exec.Command("open", f.Name()).Start()
}
