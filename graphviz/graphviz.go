package graphviz

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	gv "github.com/goccy/go-graphviz"
	"github.com/goccy/go-graphviz/cgraph"
	"github.com/oatcatx/group"
)

type Options struct {
	Title           string           // graph title
	Format          gv.Format        // output format
	RankDir         cgraph.RankDir   // direction: TB (top-bottom), LR (left-right), BT, RL
	NodeShape       cgraph.Shape     // node shape: box, ellipse, circle, etc.
	NodeColor       string           // node color
	FastFailColor   string           // color for fast-fail nodes
	SilentFailColor string           // color for silent-fail nodes
	EdgeColor       string           // edge color
	WeakEdgeStyle   cgraph.EdgeStyle // style for weak dependency edges (dashed, dotted)
	ShowGroupInfo   bool             // show group options in title
	ShowNodeSpec    bool             // show node spec details
}

func DefaultOptions() *Options {
	return &Options{
		Format:          gv.PNG,
		RankDir:         cgraph.TBRank,
		NodeShape:       cgraph.BoxShape,
		NodeColor:       "#7FFFD4",
		FastFailColor:   "#D2042D",
		SilentFailColor: "#A9A9A9",
		EdgeColor:       "#333333",
		WeakEdgeStyle:   cgraph.DashedEdgeStyle,
		ShowGroupInfo:   true,
		ShowNodeSpec:    true,
	}
}

func Render(ctx context.Context, inspector group.Inspector, opts *Options, w io.Writer) error {
	if opts == nil {
		opts = DefaultOptions()
	}

	g, err := gv.New(ctx)
	if err != nil {
		return fmt.Errorf("failed to create graphviz: %w", err)
	}
	defer g.Close()

	graph, err := g.Graph()
	if err != nil {
		return fmt.Errorf("failed to create graph: %w", err)
	}
	defer graph.Close()

	info := inspector.Inspect()

	// Set graph attributes
	if opts.Title != "" {
		graph.SetLabel(opts.Title)
	} else if opts.ShowGroupInfo {
		graph.SetLabel(buildGraphTitle(info))
	}
	graph.SetLabelLocation(cgraph.TopLocation)
	graph.SetRankDir(opts.RankDir)

	// Create nodes
	nodeMap := make(map[int]*cgraph.Node, len(info.Nodes))
	for _, n := range info.Nodes {
		node, err := graph.CreateNodeByName(nodeName(n))
		if err != nil {
			return fmt.Errorf("failed to create node %v: %w", n.Key, err)
		}
		node.SetShape(opts.NodeShape)
		node.SetStyle(cgraph.FilledNodeStyle)
		node.SetFontColor("black")
		switch {
		case n.FastFail && n.SilentFail:
			// gradient color effect for silent-fast-fail
			node.SetFillColor(opts.FastFailColor + ":" + opts.SilentFailColor)
		case n.FastFail:
			node.SetFillColor(opts.FastFailColor)
		case n.SilentFail:
			node.SetFillColor(opts.SilentFailColor)
		default:
			node.SetFillColor(opts.NodeColor)
		}
		if opts.ShowNodeSpec {
			node.SetLabel(buildNodeLabel(n))
		}
		nodeMap[n.Idx] = node
	}

	// Create edges
	for _, n := range info.Nodes {
		toNode := nodeMap[n.Idx]
		for _, depIdx := range n.Deps {
			fromNode := nodeMap[depIdx]
			edge, err := graph.CreateEdgeByName("", fromNode, toNode)
			if err != nil {
				return fmt.Errorf("failed to create edge: %w", err)
			}
			edge.SetColor(opts.EdgeColor)
			edge.SetLabel("") // empty label for strong edges
		}
		for _, depIdx := range n.WeakDeps {
			fromNode := nodeMap[depIdx]
			edge, err := graph.CreateEdgeByName("", fromNode, toNode)
			if err != nil {
				return fmt.Errorf("failed to create edge: %w", err)
			}
			edge.SetColor(opts.EdgeColor)
			edge.SetStyle(opts.WeakEdgeStyle)
			edge.SetLabel("weak")
			edge.SetFontSize(10)
		}
	}

	if err := g.Render(ctx, graph, opts.Format, w); err != nil {
		return fmt.Errorf("failed to render graph: %w", err)
	}
	return nil
}

func RenderImage(ctx context.Context, inspector group.Inspector, opts *Options) (image.Image, error) {
	var renderOpts *Options
	if opts != nil {
		o := *opts
		o.Format = gv.PNG
		renderOpts = &o
	}

	var buf bytes.Buffer
	if err := Render(ctx, inspector, renderOpts, &buf); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(&buf)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}
	return img, nil
}

func RenderToFile(ctx context.Context, inspector group.Inspector, opts *Options, filename string) error {
	if opts == nil {
		opts = DefaultOptions()
		// Infer format from filename extension
		opts.Format = inferFormat(filename)
	}
	var buf bytes.Buffer
	if err := Render(ctx, inspector, opts, &buf); err != nil {
		return err
	}
	return os.WriteFile(filename, buf.Bytes(), 0644)
}

// DOT returns the graph in Graphviz DOT format
func DOT(ctx context.Context, inspector group.Inspector, opts *Options) (string, error) {
	var renderOpts Options
	if opts == nil {
		renderOpts = *DefaultOptions()
	} else {
		renderOpts = *opts
	}
	renderOpts.Format = gv.XDOT
	var buf bytes.Buffer
	if err := Render(ctx, inspector, &renderOpts, &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// URL returns a GraphvizOnline URL for visualizing the graph
func URL(ctx context.Context, inspector group.Inspector, opts *Options) (string, error) {
	dot, err := DOT(ctx, inspector, opts)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("https://dreampuf.github.io/GraphvizOnline/#%s", url.PathEscape(dot)), nil
}

func buildGraphTitle(info group.GraphInfo) string {
	title := fmt.Sprintf("Group: %s", info.Prefix)
	var infoParts []string
	if info.Limit > 0 {
		infoParts = append(infoParts, fmt.Sprintf("limit=%d", info.Limit))
	}
	if info.HasPre {
		infoParts = append(infoParts, "pre=✓")
	}
	if info.HasAfter {
		infoParts = append(infoParts, "after=✓")
	}
	if info.Timeout > 0 {
		infoParts = append(infoParts, fmt.Sprintf("timeout=%s", info.Timeout))
	}
	if info.HasErrC {
		infoParts = append(infoParts, "errC=✓")
	}
	if info.Log {
		infoParts = append(infoParts, "log=✓")
	}
	if len(infoParts) > 0 {
		return fmt.Sprintf("%s\\n[%s]", title, strings.Join(infoParts, " | "))
	}
	return title
}

func buildNodeLabel(n group.NodeInfo) string {
	name := nodeName(n)
	var details []string
	if n.FastFail {
		details = append(details, "⚡︎ fast-fail")
	}
	if n.SilentFail {
		details = append(details, "⊘ silent-fail")
	}
	if n.Retry > 0 {
		details = append(details, fmt.Sprintf("↻ retry=%d", n.Retry))
	}
	if n.HasPre {
		details = append(details, "▶ pre")
	}
	if n.HasAfter {
		details = append(details, "◀ after")
	}
	if n.HasRollback {
		details = append(details, "↩ rollback")
	}
	if n.Timeout > 0 {
		details = append(details, fmt.Sprintf("⏱ timeout=%s", n.Timeout))
	}
	if len(details) == 0 {
		return name
	}
	return fmt.Sprintf("%s\\n─────\\n%s", name, strings.Join(details, "\\n"))
}

func nodeName(n group.NodeInfo) string {
	if n.Key != nil {
		return fmt.Sprintf("%v", n.Key)
	}
	return fmt.Sprintf("node_%d", n.Idx)
}

func inferFormat(filename string) gv.Format {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".dot":
		return gv.XDOT
	case ".svg":
		return gv.SVG
	case ".jpg", ".jpeg":
		return gv.JPG
	default:
		return gv.PNG
	}
}
