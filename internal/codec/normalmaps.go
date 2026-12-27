package codec

import (
	"encoding/binary"
	"fmt"
)

// Formatos GPU de normal map no cabeçalho BCT.
const (
	GPUFmtBC5  = 0x1B
	GPUFmtCTX1 = 0x1C
)

// decodeBC4Block decodifica um bloco BC4 de 8 bytes em 16 valores.
func decodeBC4Block(block []byte) [16]uint8 {
	var out [16]uint8
	a0 := int(block[0])
	a1 := int(block[1])
	var bits uint64
	for k := 0; k < 6; k++ {
		bits |= uint64(block[2+k]) << (8 * k)
	}
	var pal [8]int
	pal[0], pal[1] = a0, a1
	if a0 > a1 {
		for i := 1; i <= 6; i++ {
			pal[i+1] = ((7-i)*a0 + i*a1) / 7
		}
	} else {
		for i := 1; i <= 4; i++ {
			pal[i+1] = ((5-i)*a0 + i*a1) / 5
		}
		pal[6], pal[7] = 0, 255
	}
	for i := 0; i < 16; i++ {
		out[i] = uint8(pal[(bits>>(3*i))&7])
	}
	return out
}

// encodeBC4Block codifica 16 valores num bloco BC4 de 8 bytes.
func encodeBC4Block(vals [16]uint8) [8]byte {
	var out [8]byte
	a0, a1 := int(vals[0]), int(vals[0])
	for _, v := range vals[1:] {
		if int(v) > a0 {
			a0 = int(v)
		}
		if int(v) < a1 {
			a1 = int(v)
		}
	}
	eq := a0 == a1
	a0Adj, a1Adj := a0, a1
	if eq && a0 < 255 {
		a0Adj = a0 + 1
	}
	if eq && a0 == 255 {
		a1Adj = 254
	}
	var pal [8]int
	pal[0], pal[1] = a0Adj, a1Adj
	for i := 1; i <= 6; i++ {
		pal[i+1] = ((7-i)*a0Adj + i*a1Adj) / 7
	}
	var bits uint64
	for i := 0; i < 16; i++ {
		v := int(vals[i])
		index := 0
		best := absInt(pal[0] - v)
		for j := 1; j < 8; j++ {
			if d := absInt(pal[j] - v); d < best {
				best = d
				index = j
			}
		}
		bits |= uint64(index) << (3 * i)
	}
	out[0] = byte(a0Adj)
	out[1] = byte(a1Adj)
	for k := 0; k < 6; k++ {
		out[2+k] = byte((bits >> (8 * k)) & 0xFF)
	}
	return out
}

func untileSwap16(data []byte, width, height, blog int) ([]byte, bool) {
	if width < 4 || height < 4 || width%4 != 0 || height%4 != 0 {
		return nil, false
	}
	bx, by := width/4, height/4
	bsize := 1 << blog
	span := TiledLevelSpan(width, height, blog)
	end := span
	if len(data) < end {
		end = len(data)
	}
	src, err := Swap16(data[:end])
	if err != nil {
		return nil, false
	}
	linear := make([]byte, bx*by*bsize)
	for y := 0; y < by; y++ {
		for x := 0; x < bx; x++ {
			s := TiledOffset(x, y, bx, blog)
			if s+bsize > len(src) {
				return nil, false
			}
			d := (y*bx + x) * bsize
			copy(linear[d:d+bsize], src[s:s+bsize])
		}
	}
	return linear, true
}

func tileSwap16(linear []byte, width, height, blog int, oldPayload []byte) []byte {
	bx, by := width/4, height/4
	bsize := 1 << blog
	swapped, _ := Swap16(linear)
	span := len(swapped)
	if levelSpan := TiledLevelSpan(width, height, blog); levelSpan > span {
		span = levelSpan
	}
	tiled := make([]byte, span)
	if len(oldPayload) >= span {
		copy(tiled, oldPayload[:span])
	}
	for y := 0; y < by; y++ {
		for x := 0; x < bx; x++ {
			src := (y*bx + x) * bsize
			dst := TiledOffset(x, y, bx, blog)
			end := src + bsize
			if end > len(swapped) {
				end = len(swapped)
			}
			if src < end {
				copy(tiled[dst:dst+(end-src)], swapped[src:end])
			}
		}
	}
	return tiled
}

// DecodeBC5Level decodifica BC5/DXN (canais X/Y em 8 bytes cada).
func DecodeBC5Level(data []byte, width, height int) ([]byte, bool) {
	linear, ok := untileSwap16(data, width, height, 4)
	if !ok {
		return nil, false
	}
	bx, by := width/4, height/4
	out := make([]byte, height*width*4)
	for i := 0; i < len(out); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = 0, 0, 255, 255
	}
	for b := 0; b < bx*by; b++ {
		block := linear[b*16 : (b+1)*16]
		nx := decodeBC4Block(block[:8])
		ny := decodeBC4Block(block[8:16])
		blockX, blockY := b%bx, b/bx
		for py := 0; py < 4; py++ {
			for px := 0; px < 4; px++ {
				dest := ((blockY*4+py)*width + blockX*4 + px) * 4
				out[dest] = nx[py*4+px]
				out[dest+1] = ny[py*4+px]
				out[dest+2] = 255
				out[dest+3] = 255
			}
		}
	}
	return out, true
}

// EncodeBC5Tiled codifica RGBA em BC5 tiled preservando padding/tail.
func EncodeBC5Tiled(rgba []byte, width, height int, oldPayload []byte) ([]byte, error) {
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(width*height*4))
	}
	bx, by := width/4, height/4
	linear := make([]byte, 0, bx*by*16)
	for blockY := 0; blockY < by; blockY++ {
		for blockX := 0; blockX < bx; blockX++ {
			var nx, ny [16]uint8
			idx := 0
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					off := ((blockY*4+py)*width + blockX*4 + px) * 4
					nx[idx] = rgba[off]
					ny[idx] = rgba[off+1]
					idx++
				}
			}
			ex := encodeBC4Block(nx)
			ey := encodeBC4Block(ny)
			linear = append(linear, ex[:]...)
			linear = append(linear, ey[:]...)
		}
	}
	return tileSwap16(linear, width, height, 4, oldPayload), nil
}

// DecodeCTX1Level decodifica CTX1 (2 canais com índices de 2 bits).
func DecodeCTX1Level(data []byte, width, height int) ([]byte, bool) {
	linear, ok := untileSwap16(data, width, height, 3)
	if !ok {
		return nil, false
	}
	bx, by := width/4, height/4
	out := make([]byte, height*width*4)
	for i := 0; i < len(out); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = 0, 0, 255, 255
	}
	for b := 0; b < bx*by; b++ {
		block := linear[b*8 : (b+1)*8]
		x0, y0 := int(block[0]), int(block[1])
		x1, y1 := int(block[2]), int(block[3])
		idxU32 := binary.LittleEndian.Uint32(block[4:8])
		px := [4]int{x0, x1, (2*x0 + x1) / 3, (x0 + 2*x1) / 3}
		py := [4]int{y0, y1, (2*y0 + y1) / 3, (y0 + 2*y1) / 3}
		blockX, blockY := b%bx, b/bx
		for i := 0; i < 16; i++ {
			side := (idxU32 >> (2 * i)) & 3
			row, col := i/4, i%4
			dest := ((blockY*4+row)*width + blockX*4 + col) * 4
			out[dest] = uint8(px[side])
			out[dest+1] = uint8(py[side])
			out[dest+2] = 255
			out[dest+3] = 255
		}
	}
	return out, true
}

// EncodeCTX1Tiled codifica RGBA em CTX1 tiled.
func EncodeCTX1Tiled(rgba []byte, width, height int, oldPayload []byte) ([]byte, error) {
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(width*height*4))
	}
	bx, by := width/4, height/4
	linear := make([]byte, 0, bx*by*8)
	for blockY := 0; blockY < by; blockY++ {
		for blockX := 0; blockX < bx; blockX++ {
			var nx, ny [16]int
			idx := 0
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					off := ((blockY*4+py)*width + blockX*4 + px) * 4
					nx[idx] = int(rgba[off])
					ny[idx] = int(rgba[off+1])
					idx++
				}
			}
			xmin, xmax := nx[0], nx[0]
			ymin, ymax := ny[0], ny[0]
			for i := 1; i < 16; i++ {
				if nx[i] < xmin {
					xmin = nx[i]
				}
				if nx[i] > xmax {
					xmax = nx[i]
				}
				if ny[i] < ymin {
					ymin = ny[i]
				}
				if ny[i] > ymax {
					ymax = ny[i]
				}
			}
			type candidate struct {
				x0, y0, x1, y1 int
			}
			cands := []candidate{
				{xmin, ymin, xmax, ymax},
				{xmin, ymax, xmax, ymin},
			}
			var bestX0, bestY0, bestX1, bestY1 int
			var bestIdx [16]int
			bestErr := -1
			for _, c := range cands {
				px := [4]int{c.x0, c.x1, (2*c.x0 + c.x1) / 3, (c.x0 + 2*c.x1) / 3}
				py := [4]int{c.y0, c.y1, (2*c.y0 + c.y1) / 3, (c.y0 + 2*c.y1) / 3}
				var idxs [16]int
				total := 0
				for i := 0; i < 16; i++ {
					bestSide := 0
					bestSideErr := sq(nx[i]-px[0]) + sq(ny[i]-py[0])
					for s := 1; s < 4; s++ {
						e := sq(nx[i]-px[s]) + sq(ny[i]-py[s])
						if e < bestSideErr {
							bestSideErr = e
							bestSide = s
						}
					}
					idxs[i] = bestSide
					total += bestSideErr
				}
				if bestErr < 0 || total < bestErr {
					bestErr = total
					bestX0, bestY0, bestX1, bestY1 = c.x0, c.y0, c.x1, c.y1
					bestIdx = idxs
				}
			}
			var bits uint32
			for i := 0; i < 16; i++ {
				bits |= uint32(bestIdx[i]) << (2 * i)
			}
			block := make([]byte, 8)
			block[0] = byte(bestX0)
			block[1] = byte(bestY0)
			block[2] = byte(bestX1)
			block[3] = byte(bestY1)
			binary.LittleEndian.PutUint32(block[4:8], bits)
			linear = append(linear, block...)
		}
	}
	return tileSwap16(linear, width, height, 3, oldPayload), nil
}

var _ = fmt.Sprintf
