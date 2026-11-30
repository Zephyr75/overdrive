package convex

import "sort"

// Which pieces touch which, and over how much area: what holds a structure up
//
// Pieces are named by ids the caller chooses, so a piece keeps its id while
// others are cut and replaced around it
type Graph struct {
	links map[int]map[int]float64
}

func NewGraph() *Graph {
	return &Graph{links: map[int]map[int]float64{}}
}

// Adds a piece with no links, which is a no-op when it is already there
func (graph *Graph) AddPiece(id int) {
	if graph.links[id] == nil {
		graph.links[id] = map[int]float64{}
	}
}

// Removes a piece and every link to it
func (graph *Graph) RemovePiece(id int) {
	for other := range graph.links[id] {
		delete(graph.links[other], id)
	}
	delete(graph.links, id)
}

// Links two pieces over the given contact area, both ways
func (graph *Graph) Link(a, b int, area float64) {
	graph.AddPiece(a)
	graph.AddPiece(b)
	graph.links[a][b] = area
	graph.links[b][a] = area
}

// The pieces linked to id, sorted so a walk over them is the same on every run
func (graph *Graph) Neighbours(id int) []int {
	var out []int
	for other := range graph.links[id] {
		out = append(out, other)
	}
	sort.Ints(out)
	return out
}

// The contact area between two pieces, 0 when they are not linked
func (graph *Graph) Area(a, b int) float64 {
	return graph.links[a][b]
}

// Every piece in the graph, sorted
func (graph *Graph) Pieces() []int {
	var out []int
	for id := range graph.links {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// Links every pair of pieces whose faces touch over more than minArea
//
// Pairs whose bounds are apart are skipped before any face is compared; the
// rest is quadratic, which a house's few hundred pieces afford at load
func Connect(pieces map[int]*Polyhedron, gap, minArea float64) *Graph {
	graph := NewGraph()
	ids := make([]int, 0, len(pieces))
	for id := range pieces {
		ids = append(ids, id)
		graph.AddPiece(id)
	}
	sort.Ints(ids)
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if area := ContactArea(pieces[a], pieces[b], gap); area > minArea {
				graph.Link(a, b, area)
			}
		}
	}
	return graph
}

// Replaces a cut piece by its halves, relinking each half to whichever of the
// old piece's neighbours it still touches
//
// The halves are not linked to each other: the blade went between them. A
// neighbour that touched the old piece only on one side of the cut ends up
// linked to that half alone, which is what makes a cut wall drop its top.
func (graph *Graph) Replace(old int, halves map[int]*Polyhedron, pieces map[int]*Polyhedron, gap, minArea float64) {
	neighbours := graph.Neighbours(old)
	graph.RemovePiece(old)
	for id, half := range halves {
		graph.AddPiece(id)
		for _, other := range neighbours {
			if area := ContactArea(half, pieces[other], gap); area > minArea {
				graph.Link(id, other, area)
			}
		}
	}
}

// The pieces a chain of links joins to an anchor, which therefore stand; every
// other piece has lost its support and falls
func (graph *Graph) Supported(anchored func(id int) bool) map[int]bool {
	standing := map[int]bool{}
	var queue []int
	for _, id := range graph.Pieces() {
		if anchored(id) {
			standing[id] = true
			queue = append(queue, id)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, other := range graph.Neighbours(id) {
			if !standing[other] {
				standing[other] = true
				queue = append(queue, other)
			}
		}
	}
	return standing
}

// Splits the pieces into connected islands, each sorted, islands in order of their smallest id
//
// A falling island can be one body rather than one per piece
func (graph *Graph) Islands(within func(id int) bool) [][]int {
	seen := map[int]bool{}
	var islands [][]int
	for _, id := range graph.Pieces() {
		if seen[id] || !within(id) {
			continue
		}
		island := []int{id}
		seen[id] = true
		for i := 0; i < len(island); i++ {
			for _, other := range graph.Neighbours(island[i]) {
				if !seen[other] && within(other) {
					seen[other] = true
					island = append(island, other)
				}
			}
		}
		sort.Ints(island)
		islands = append(islands, island)
	}
	return islands
}
