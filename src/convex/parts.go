package convex

// Groups triangles into loose parts: two triangles are in one part when a chain
// of shared vertices joins them
//
// Sharing is by vertex index, not by position, so two cubes whose corners merely
// coincide stay two parts. That is what lets an artist stack pieces in Blender
// as separate loose parts of one object. Returns triangle indices per part, in
// the order each part's first triangle appears
func LooseParts(triangles [][3]int) [][]int {
	parent := map[int]int{}
	var find func(int) int
	find = func(v int) int {
		p, seen := parent[v]
		if !seen || p == v {
			parent[v] = v
			return v
		}
		root := find(p)
		parent[v] = root
		return root
	}
	for _, tri := range triangles {
		a := find(tri[0])
		for _, v := range tri[1:] {
			if b := find(v); b != a {
				parent[b] = a
			}
		}
	}
	partOf := map[int]int{}
	var parts [][]int
	for t, tri := range triangles {
		root := find(tri[0])
		part, seen := partOf[root]
		if !seen {
			part = len(parts)
			partOf[root] = part
			parts = append(parts, nil)
		}
		parts[part] = append(parts[part], t)
	}
	return parts
}
