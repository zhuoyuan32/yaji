package main

// A layered layout is what both the flow chart and the class diagram need: the
// nodes in the layers their edges reach them from, an order within a layer that
// keeps the edges short, and nothing that a cycle can spin on. These helpers are
// that, over indices rather than nodes, so each diagram keeps its own shapes.

// layerNodes puts every node one layer below the furthest node an edge reaches
// it from. A node a cycle keeps out of the queue goes below the furthest node
// that reaches it, in passes that always end.
func layerNodes(n int, edges [][2]int) []int {
	incoming := make([]int, n)
	out := make([][]int, n)
	in := make([][]int, n)
	for _, e := range edges {
		if e[0] == e[1] {
			continue
		}
		out[e[0]] = append(out[e[0]], e[1])
		in[e[1]] = append(in[e[1]], e[0])
		incoming[e[1]]++
	}
	layer := make([]int, n)
	placed := make([]bool, n)
	var queue []int
	for i, count := range incoming {
		if count == 0 {
			queue = append(queue, i)
		}
	}
	if len(queue) == 0 && n > 0 {
		queue = append(queue, 0)
	}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if placed[at] {
			continue
		}
		placed[at] = true
		for _, to := range out[at] {
			if layer[at]+1 > layer[to] {
				layer[to] = layer[at] + 1
			}
			incoming[to]--
			if incoming[to] <= 0 {
				queue = append(queue, to)
			}
		}
	}
	for pass := 0; pass < n; pass++ {
		changed := false
		for i := 0; i < n; i++ {
			if placed[i] {
				continue
			}
			best := -1
			for _, f := range in[i] {
				if placed[f] && layer[f] >= best {
					best = layer[f]
				}
			}
			if best >= 0 {
				layer[i] = best + 1
				placed[i] = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	last := 0
	for _, l := range layer {
		if l > last {
			last = l
		}
	}
	for i := range layer {
		if !placed[i] {
			layer[i] = last + 1
		}
	}
	return layer
}

// orderByBarycentre returns a place for every node within its layer, sweeping
// down and up twice by the middle of a node's neighbours so that the edges
// cross as little as the diagram allows.
func orderByBarycentre(n int, edges [][2]int, layer func(int) int) []int {
	out := make([][]int, n)
	in := make([][]int, n)
	for _, e := range edges {
		if e[0] == e[1] {
			continue
		}
		out[e[0]] = append(out[e[0]], e[1])
		in[e[1]] = append(in[e[1]], e[0])
	}
	depth := 0
	for i := 0; i < n; i++ {
		if l := layer(i); l > depth {
			depth = l
		}
	}
	layers := make([][]int, depth+1)
	place := make([]int, n)
	for i := 0; i < n; i++ {
		layers[layer(i)] = append(layers[layer(i)], i)
	}
	for _, list := range layers {
		sortIntsBy(list, func(a, b int) bool { return a < b })
	}
	reindex := func() {
		for _, list := range layers {
			for k, at := range list {
				place[at] = k
			}
		}
	}
	reindex()
	key := make([]float32, n)
	sweep := func(list []int, neighbours [][]int) {
		for _, node := range list {
			var sum float32
			var count int
			for _, other := range neighbours[node] {
				// Only the neighbours that sit in the layer we order by.
				if layer(other) == layer(node) {
					continue
				}
				sum += float32(place[other])
				count++
			}
			if count == 0 {
				key[node] = float32(place[node])
				continue
			}
			key[node] = sum / float32(count)
		}
		sortIntsBy(list, func(a, b int) bool {
			if key[a] != key[b] {
				return key[a] < key[b]
			}
			return place[a] < place[b]
		})
		reindex()
	}
	for pass := 0; pass < 4; pass++ {
		if pass%2 == 0 {
			for i := 1; i < len(layers); i++ {
				sweep(layers[i], in)
			}
			continue
		}
		for i := len(layers) - 2; i >= 0; i-- {
			sweep(layers[i], out)
		}
	}
	return place
}

// sortIntsBy sorts a small list of indices by less, in place.
func sortIntsBy(list []int, less func(a, b int) bool) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && less(list[j], list[j-1]); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}
