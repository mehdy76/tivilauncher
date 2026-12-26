package remotemic

// Tables of IMA ADPCM.
var (
	steps = [...]int{
		7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
		50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307,
		337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066,
		2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899,
		15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767,
	}
	indexes = [...]int{-1, -1, -1, -1, 2, 4, 6, 8}
)

// decoder turns each half byte into one sample, from the previous one.
type decoder struct {
	value int
	index int
}

func (d *decoder) reset(value int16, index byte) {
	d.value, d.index = int(value), min(int(index), len(steps)-1)
}

func (d *decoder) next(nibble byte) int16 {
	step := steps[d.index]
	diff := step >> 3
	if nibble&1 != 0 {
		diff += step >> 2
	}
	if nibble&2 != 0 {
		diff += step >> 1
	}
	if nibble&4 != 0 {
		diff += step
	}
	if nibble&8 != 0 {
		diff = -diff
	}
	d.value = max(-32768, min(32767, d.value+diff))
	d.index = max(0, min(len(steps)-1, d.index+indexes[nibble&7]))
	return int16(d.value)
}

// decode appends the samples, the high half of each byte first.
func (d *decoder) decode(out []int16, data []byte) []int16 {
	for _, b := range data {
		out = append(out, d.next(b>>4), d.next(b&15))
	}
	return out
}
