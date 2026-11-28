package construct_task_definitions

// mask is a fixed-size bitset over the candidate rows of one projection. The
// cover search intersects masks, so a copy is O(candidates/64) and never
// touches the graph.
type mask struct {
	words []uint64
}

func newMask(size int) mask {
	return mask{words: make([]uint64, (size+63)/64)}
}

func (m mask) clone() mask {
	words := make([]uint64, len(m.words))
	copy(words, m.words)
	return mask{words: words}
}

func (m mask) set(index int) {
	m.words[index/64] |= 1 << uint(index%64)
}

func (m mask) has(index int) bool {
	return m.words[index/64]&(1<<uint(index%64)) != 0
}

func (m mask) with(other mask) mask {
	result := m.clone()
	for index := range result.words {
		result.words[index] &= other.words[index]
	}
	return result
}

// covers reports whether every set bit of subset is also set in m.
func (m mask) covers(subset mask) bool {
	for index := range m.words {
		if subset.words[index]&^m.words[index] != 0 {
			return false
		}
	}
	return true
}

func (m mask) intersects(other mask) bool {
	for index := range m.words {
		if m.words[index]&other.words[index] != 0 {
			return true
		}
	}
	return false
}

func (m mask) count() int {
	total := 0
	for _, word := range m.words {
		total += popcount(word)
	}
	return total
}

func (m mask) equal(other mask) bool {
	if len(m.words) != len(other.words) {
		return false
	}
	for index := range m.words {
		if m.words[index] != other.words[index] {
			return false
		}
	}
	return true
}

func (m mask) empty() bool {
	for _, word := range m.words {
		if word != 0 {
			return false
		}
	}
	return true
}

// indices returns the set bit positions in ascending order.
func (m mask) indices() []int {
	positions := make([]int, 0, m.count())
	for index := range m.words {
		word := m.words[index]
		for word != 0 {
			bit := lowBit(word)
			positions = append(positions, index*64+bit)
			word &^= 1 << uint(bit)
		}
	}
	return positions
}

func popcount(word uint64) int {
	total := 0
	for word != 0 {
		word &= word - 1
		total++
	}
	return total
}

func lowBit(word uint64) int {
	bit := 0
	for word&1 == 0 {
		word >>= 1
		bit++
	}
	return bit
}
