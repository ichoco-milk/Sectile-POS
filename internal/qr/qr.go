// Package qr draws a text as a QR code, for the invoices. It follows ISO/IEC 18004, with only what they need: bytes, and the
// level of correction M, with which it is read even if some 15 % of it is stained.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// Those of the level M, for each version from 1 to maxVersion.
var (
	correctionPerBlock = [...]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26}
	blockCounts        = [...]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16}
)

const (
	maxVersion = 20
	// formatM are the bits of the level M in the format.
	formatM = 0
)

// ErrTooLong means that the text does not fit.
var ErrTooLong = errors.New("the text is too long for a QR code")

// Code is a square of modules, which are dark or light.
type Code struct {
	Size int
	// dark and isFixed are by row and column. The fixed ones are those that do not have data.
	dark, isFixed [][]bool
}

// New returns that of a text.
func New(text string) (*Code, error) {
	for version := 1; version <= maxVersion; version++ {
		if data, fits := encode(text, version); fits {
			return draw(withCorrection(data, version), version), nil
		}
	}
	return nil, fmt.Errorf("%w: %d bytes", ErrTooLong, len(text))
}

// IsDark tells about a module. Those outside are light.
func (c *Code) IsDark(row, column int) bool {
	return row >= 0 && row < c.Size && column >= 0 && column < c.Size && c.dark[row][column]
}

// Path returns the dark modules as that of an SVG, in which each one measures 1.
func (c *Code) Path() string {
	var path strings.Builder
	for row := range c.Size {
		for column := 0; column < c.Size; column++ {
			start := column
			for c.IsDark(row, column) {
				column++
			}
			if width := column - start; width > 0 {
				fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start, row, width, width)
			}
		}
	}
	return path.String()
}

// moduleCount returns how many modules of a version have data or correction.
func moduleCount(version int) int {
	count := (16*version+128)*version + 64
	if version >= 2 {
		alignments := version/7 + 2
		count -= (25*alignments-10)*alignments - 55
		if version >= 7 {
			count -= 36
		}
	}
	return count
}

func dataLength(version int) int {
	return moduleCount(version)/8 - correctionPerBlock[version]*blockCounts[version]
}

// encode returns the data of a version, or false if the text does not fit in it.
func encode(text string, version int) (data []byte, fits bool) {
	var bits []bool
	add := func(value, count int) {
		for i := count - 1; i >= 0; i-- {
			bits = append(bits, value>>i&1 == 1)
		}
	}
	lengthBits := 8
	if version >= 10 {
		lengthBits = 16
	}
	capacity := dataLength(version) * 8
	if len(text) >= 1<<lengthBits || 4+lengthBits+len(text)*8 > capacity {
		return nil, false
	}
	add(0b0100, 4) // Bytes.
	add(len(text), lengthBits)
	for _, char := range []byte(text) {
		add(int(char), 8)
	}
	add(0, min(4, capacity-len(bits)))
	add(0, (8-len(bits)%8)%8)
	for padding := 0xEC; len(bits) < capacity; padding ^= 0xEC ^ 0x11 {
		add(padding, 8)
	}
	data = make([]byte, len(bits)/8)
	for i, bit := range bits {
		if bit {
			data[i/8] |= 0x80 >> (i % 8)
		}
	}
	return data, true
}

// withCorrection splits the data in blocks, adds to each one what repairs it, and mixes them all.
func withCorrection(data []byte, version int) []byte {
	count, correction := blockCounts[version], correctionPerBlock[version]
	total := moduleCount(version) / 8
	shortBlocks, shortData := count-total%count, total/count-correction
	divisor := divisorOf(correction)

	blocks, corrections := make([][]byte, count), make([][]byte, count)
	for i := range blocks {
		length := shortData
		if i >= shortBlocks {
			length++
		}
		blocks[i], data = data[:length], data[length:]
		corrections[i] = remainder(blocks[i], divisor)
	}
	mixed := make([]byte, 0, total)
	for _, list := range [][][]byte{blocks, corrections} {
		for i := range shortData + correction + 1 {
			for _, block := range list {
				if i < len(block) {
					mixed = append(mixed, block[i])
				}
			}
		}
	}
	return mixed
}

// multiply is that of the field of 256 elements that the correction uses.
func multiply(x, y byte) byte {
	product := 0
	for i := 7; i >= 0; i-- {
		product = product<<1 ^ product>>7*0x11D
		product ^= int(y>>i&1) * int(x)
	}
	return byte(product)
}

func divisorOf(degree int) []byte {
	divisor := make([]byte, degree)
	divisor[degree-1] = 1
	root := byte(1)
	for range degree {
		for i := range divisor {
			divisor[i] = multiply(divisor[i], root)
			if i+1 < degree {
				divisor[i] ^= divisor[i+1]
			}
		}
		root = multiply(root, 2)
	}
	return divisor
}

func remainder(data, divisor []byte) []byte {
	result := make([]byte, len(divisor))
	for _, value := range data {
		factor := value ^ result[0]
		copy(result, result[1:])
		result[len(result)-1] = 0
		for i, coefficient := range divisor {
			result[i] ^= multiply(coefficient, factor)
		}
	}
	return result
}

func draw(content []byte, version int) *Code {
	size := version*4 + 17
	code := &Code{Size: size, dark: newSquare(size), isFixed: newSquare(size)}
	code.drawFixed(version)
	code.drawContent(content)

	// The best mask is the one with the fewest patterns that confuse a reader.
	best, lowest := 0, -1
	for mask := range 8 {
		code.applyMask(mask)
		code.drawFormat(mask)
		if penalty := code.penalty(); lowest < 0 || penalty < lowest {
			best, lowest = mask, penalty
		}
		code.applyMask(mask) // Again, which undoes it.
	}
	code.applyMask(best)
	code.drawFormat(best)
	return code
}

func newSquare(size int) [][]bool {
	square := make([][]bool, size)
	for i := range square {
		square[i] = make([]bool, size)
	}
	return square
}

func (c *Code) setFixed(row, column int, isDark bool) {
	if row >= 0 && row < c.Size && column >= 0 && column < c.Size {
		c.dark[row][column], c.isFixed[row][column] = isDark, true
	}
}

func (c *Code) drawFixed(version int) {
	for i := range c.Size {
		c.setFixed(6, i, i%2 == 0)
		c.setFixed(i, 6, i%2 == 0)
	}
	// The squares of three of the corners, with a light border.
	for _, center := range [][2]int{{3, 3}, {3, c.Size - 4}, {c.Size - 4, 3}} {
		for i := -4; i <= 4; i++ {
			for j := -4; j <= 4; j++ {
				distance := max(i, -i, j, -j)
				c.setFixed(center[0]+i, center[1]+j, distance != 2 && distance != 4)
			}
		}
	}
	positions := alignmentPositions(version)
	last := len(positions) - 1
	for i, row := range positions {
		for j, column := range positions {
			if i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0 {
				continue // The squares of the corners are there.
			}
			for y := -2; y <= 2; y++ {
				for x := -2; x <= 2; x++ {
					c.setFixed(row+y, column+x, max(y, -y, x, -x) != 1)
				}
			}
		}
	}
	c.drawFormat(0) // Only to keep its place.
	c.drawVersion(version)
}

func alignmentPositions(version int) []int {
	if version == 1 {
		return nil
	}
	count := version/7 + 2
	step := (version*8 + count*3 + 5) / (count*4 - 4) * 2
	positions := make([]int, count)
	positions[0] = 6
	for i := 1; i < count; i++ {
		positions[i] = version*4 + 10 - (count-1-i)*step
	}
	return positions
}

func (c *Code) drawFormat(mask int) {
	data := formatM<<3 | mask
	rest := data
	for range 10 {
		rest = rest<<1 ^ rest>>9*0x537
	}
	bits := (data<<10 | rest) ^ 0x5412
	isDark := func(i int) bool { return bits>>i&1 == 1 }

	for i := range 6 {
		c.setFixed(i, 8, isDark(i))
	}
	c.setFixed(7, 8, isDark(6))
	c.setFixed(8, 8, isDark(7))
	c.setFixed(8, 7, isDark(8))
	for i := 9; i < 15; i++ {
		c.setFixed(8, 14-i, isDark(i))
	}
	for i := range 8 {
		c.setFixed(8, c.Size-1-i, isDark(i))
	}
	for i := 8; i < 15; i++ {
		c.setFixed(c.Size-15+i, 8, isDark(i))
	}
	c.setFixed(c.Size-8, 8, true)
}

func (c *Code) drawVersion(version int) {
	if version < 7 {
		return
	}
	rest := version
	for range 12 {
		rest = rest<<1 ^ rest>>11*0x1F25
	}
	bits := version<<12 | rest
	for i := range 18 {
		isDark := bits>>i&1 == 1
		c.setFixed(i/3, c.Size-11+i%3, isDark)
		c.setFixed(c.Size-11+i%3, i/3, isDark)
	}
}

// drawContent goes up and down in columns of two, from the right.
func (c *Code) drawContent(content []byte) {
	i := 0
	for right := c.Size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := range c.Size {
			row := step
			if (right+1)&2 == 0 {
				row = c.Size - 1 - step
			}
			for _, column := range []int{right, right - 1} {
				if !c.isFixed[row][column] && i < len(content)*8 {
					c.dark[row][column] = content[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (c *Code) applyMask(mask int) {
	for y := range c.Size {
		for x := range c.Size {
			var isFlipped bool
			switch mask {
			case 0:
				isFlipped = (x+y)%2 == 0
			case 1:
				isFlipped = y%2 == 0
			case 2:
				isFlipped = x%3 == 0
			case 3:
				isFlipped = (x+y)%3 == 0
			case 4:
				isFlipped = (x/3+y/2)%2 == 0
			case 5:
				isFlipped = x*y%2+x*y%3 == 0
			case 6:
				isFlipped = (x*y%2+x*y%3)%2 == 0
			case 7:
				isFlipped = ((x+y)%2+x*y%3)%2 == 0
			}
			if isFlipped && !c.isFixed[y][x] {
				c.dark[y][x] = !c.dark[y][x]
			}
		}
	}
}

// falseCorner is what looks like the square of a corner, with light at one of its sides.
var falseCorner = [...]bool{true, false, true, true, true, false, true, false, false, false, false}

func (c *Code) penalty() int {
	total, darkCount := 0, 0
	for i := range c.Size {
		total += linePenalty(c.Size, func(j int) bool { return c.dark[i][j] })
		total += linePenalty(c.Size, func(j int) bool { return c.dark[j][i] })
		for j := range c.Size {
			if c.dark[i][j] {
				darkCount++
			}
			if i > 0 && j > 0 && c.dark[i][j] == c.dark[i-1][j] && c.dark[i][j] == c.dark[i][j-1] && c.dark[i][j] == c.dark[i-1][j-1] {
				total += 3
			}
		}
	}
	// How far from a half the dark ones are, in steps of 5 %.
	all := c.Size * c.Size
	distance := max(darkCount*20-all*10, all*10-darkCount*20)
	return total + distance/all*10
}

func linePenalty(size int, isDark func(int) bool) int {
	total, length := 0, 1
	for i := 1; i <= size; i++ {
		if i < size && isDark(i) == isDark(i-1) {
			length++
			continue
		}
		if length >= 5 {
			total += length - 2
		}
		length = 1
	}
	for start := 0; start+len(falseCorner) <= size; start++ {
		forwards, backwards := true, true
		for i, want := range falseCorner {
			forwards = forwards && isDark(start+i) == want
			backwards = backwards && isDark(start+len(falseCorner)-1-i) == want
		}
		if forwards || backwards {
			total += 40
		}
	}
	return total
}
