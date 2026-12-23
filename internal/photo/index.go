package photo

// Index is a multi-index over eight 32-bit parts of the hash. Its zero value is ready to use.
type Index struct {
	parts   [8]map[uint32]int
	entries []indexEntry
}

type indexEntry struct {
	print Print
	id    int
	next  [8]int
}

func part(hash [4]uint64, i int) uint32 {
	return uint32(hash[i/2] >> (32 * (i % 2)))
}

func (idx *Index) Add(p Print, id int) {
	entry := indexEntry{print: p, id: id}
	for i := range idx.parts {
		if idx.parts[i] == nil {
			idx.parts[i] = make(map[uint32]int)
		}
		key := part(p.Hash, i)
		entry.next[i] = idx.parts[i][key]
		idx.parts[i][key] = len(idx.entries) + 1
	}
	idx.entries = append(idx.entries, entry)
}

func (idx *Index) Find(p Print) (id int, ok bool) {
	if len(idx.entries) == 0 {
		return 0, false
	}
	best := 0
	var bestPixels float64
	seen := make(map[int]struct{})
	for i, table := range idx.parts {
		key := part(p.Hash, i)
		visit := func(k uint32) {
			for n := table[k]; n != 0; n = idx.entries[n-1].next[i] {
				if _, exists := seen[n]; exists {
					continue
				}
				seen[n] = struct{}{}
				entry := idx.entries[n-1]
				pixels := float64(entry.print.Width) * float64(entry.print.Height)
				if (best == 0 || pixels > bestPixels || pixels == bestPixels && n < best) && p.Similar(entry.print) {
					best, bestPixels = n, pixels
				}
			}
		}
		// At distance <= 20, at least one of the eight parts differs in at most two bits.
		visit(key)
		for a := range 32 {
			one := key ^ (uint32(1) << a)
			visit(one)
			for b := a + 1; b < 32; b++ {
				visit(one ^ (uint32(1) << b))
			}
		}
	}
	if best == 0 {
		return 0, false
	}
	return idx.entries[best-1].id, true
}
