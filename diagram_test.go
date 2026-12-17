package main

import "testing"

// The guide's flow chart parses into nodes and labelled edges, and its ranks
// follow the arrows.
func TestParseMermaidFlowchart(t *testing.T) {
	src := "graph TD\n    A[王子服游学] --> B{山中遇美女}\n    B -->|一见钟情| C[询问身世]\n    C --> D[婴宁自称山中居住]\n"
	g := parseMermaid(src)
	if g.right {
		t.Fatal("a TD chart is not right-to-left")
	}
	if len(g.nodes) != 4 || len(g.edges) != 3 {
		t.Fatalf("nodes=%d edges=%d", len(g.nodes), len(g.edges))
	}
	if g.nodes[0].label != "王子服游学" || g.nodes[1].diamond != true {
		t.Fatalf("nodes = %+v", g.nodes)
	}
	if g.edges[1].label != "一见钟情" {
		t.Fatalf("edge label = %q", g.edges[1].label)
	}
	chart := layoutFlowChart(g)
	if len(chart.nodes) != 4 || len(chart.edges) != 3 {
		t.Fatalf("laid out %d nodes and %d edges", len(chart.nodes), len(chart.edges))
	}
	// The arrows decide the layers: A above B above C above D.
	layerOf := map[string]int{}
	for _, n := range chart.nodes {
		layerOf[n.id] = n.layer
	}
	if layerOf["A"] != 0 || layerOf["B"] != 1 || layerOf["C"] != 2 || layerOf["D"] != 3 {
		t.Fatalf("layers = %v", layerOf)
	}
}

func TestParseMermaidDirection(t *testing.T) {
	if !parseMermaid("flowchart LR\nA --> B\n").right {
		t.Fatal("LR is not read as left to right")
	}
	if len(parseMermaid("不是图\n").nodes) != 0 {
		t.Fatal("a non-chart produced nodes")
	}
}

// The markmap example is a Markdown outline; it becomes a tree by indentation.
func TestParseMarkmapOutline(t *testing.T) {
	src := "# 聊斋志异·婴宁\n- **王子服**\n  - 身份：书生\n  - 性格：痴情专一\n- **婴宁**\n  - 真身：狐仙转世\n"
	root := parseMarkmap(src)
	if len(root.children) != 3 {
		t.Fatalf("children = %+v", root.children)
	}
	if root.children[0].text != "聊斋志异·婴宁" || root.children[0].level != 0 {
		t.Fatalf("first = %+v", root.children[0])
	}
	if len(root.children[1].children) != 2 {
		t.Fatalf("second branch = %+v", root.children[1])
	}
}

// The PlantUML example lists classes with their members and their associations.
func TestParsePlantUMLClasses(t *testing.T) {
	src := "@startuml\nclass 王子服 {\n  -身份: 书生\n  +游学()\n}\nclass 婴宁 {\n  -真身: 狐仙\n}\n王子服 --> 婴宁 : 爱慕\n@enduml\n"
	classes, links := parsePlantUML(src)
	if len(classes) != 2 {
		t.Fatalf("classes = %+v", classes)
	}
	if classes[0].name != "王子服" || len(classes[0].members) != 2 {
		t.Fatalf("first class = %+v", classes[0])
	}
	if len(links) != 1 || links[0] != "王子服 → 婴宁 : 爱慕" {
		t.Fatalf("links = %v", links)
	}
}
