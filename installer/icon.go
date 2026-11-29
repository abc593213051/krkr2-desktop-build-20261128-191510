package main

import (
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
)

type iconResource struct {
	typ, id, lang uint16
	data          []byte
}
type resourceEntry struct{ name, offset uint32 }

var le = binary.LittleEndian

// Read the resource tree from disk, never execute or load the original game.
func readIcons(path string) ([]iconResource, error) {
	p, e := pe.Open(path)
	if e != nil {
		return nil, e
	}
	defer p.Close()
	var d pe.DataDirectory
	switch h := p.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		d = h.DataDirectory[2]
	case *pe.OptionalHeader64:
		d = h.DataDirectory[2]
	default:
		return nil, fmt.Errorf("Invalid PE optional header")
	}
	if d.VirtualAddress == 0 {
		return nil, nil
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	rva := func(addr, size uint32) ([]byte, error) {
		for _, s := range p.Sections {
			if addr < s.VirtualAddress {
				continue
			}
			delta := uint64(addr - s.VirtualAddress)
			if delta+uint64(size) > uint64(s.Size) {
				continue
			}
			off := uint64(s.Offset) + delta
			if off+uint64(size) <= uint64(len(raw)) {
				return raw[off : off+uint64(size)], nil
			}
		}
		return nil, fmt.Errorf("Invalid resource RVA")
	}
	tree, e := rva(d.VirtualAddress, d.Size)
	if e != nil {
		return nil, e
	}
	part := func(off, n uint32) ([]byte, error) {
		if uint64(off)+uint64(n) > uint64(len(tree)) {
			return nil, fmt.Errorf("Resource tree out of bounds")
		}
		return tree[off : off+n], nil
	}
	entries := func(off uint32) ([]resourceEntry, error) {
		h, e := part(off, 16)
		if e != nil {
			return nil, e
		}
		n := uint32(le.Uint16(h[12:])) + uint32(le.Uint16(h[14:]))
		if n > 65535 {
			return nil, fmt.Errorf("Too many resource entries")
		}
		b, e := part(off+16, n*8)
		if e != nil {
			return nil, e
		}
		a := make([]resourceEntry, n)
		for i := range a {
			a[i] = resourceEntry{le.Uint32(b[i*8:]), le.Uint32(b[i*8+4:])}
		}
		return a, nil
	}
	leaves := func(t resourceEntry) ([]struct {
		id, lang uint32
		data     []byte
	}, error) { var out []struct {
		id, lang uint32
		data     []byte
	}; if t.offset&0x80000000 == 0 {
		return out, nil
	}; ns, e := entries(t.offset & 0x7fffffff); if e != nil {
		return nil, e
	}; for _, n := range ns {
		if n.offset&0x80000000 == 0 {
			continue
		}
		ls, e := entries(n.offset & 0x7fffffff)
		if e != nil {
			return nil, e
		}
		for _, l := range ls {
			if l.offset&0x80000000 != 0 || l.name > 65535 {
				continue
			}
			b, e := part(l.offset, 16)
			if e != nil {
				return nil, e
			}
			v, e := rva(le.Uint32(b), le.Uint32(b[4:]))
			if e != nil {
				return nil, e
			}
			out = append(out, struct {
				id, lang uint32
				data     []byte
			}{n.name, l.name, v})
		}
	}; return out, nil }
	types, e := entries(0)
	if e != nil {
		return nil, e
	}
	var gr, im resourceEntry
	for _, t := range types {
		switch t.name {
		case 14:
			gr = t
		case 3:
			im = t
		}
	}
	if gr.offset == 0 || im.offset == 0 {
		return nil, nil
	}
	gs, e := leaves(gr)
	if e != nil {
		return nil, e
	}
	is, e := leaves(im)
	if e != nil {
		return nil, e
	}
	if len(gs) == 0 {
		return nil, nil
	}
	g := gs[0]
	if len(g.data) < 6 || le.Uint16(g.data) != 0 || le.Uint16(g.data[2:]) != 1 {
		return nil, fmt.Errorf("Invalid icon group")
	}
	count := int(le.Uint16(g.data[4:]))
	if count == 0 || 6+14*count > len(g.data) {
		return nil, fmt.Errorf("Invalid icon group length")
	}
	out := []iconResource{{14, 1, uint16(g.lang), g.data}}
	seen := map[uint16]bool{}
	for i := 0; i < count; i++ {
		id := le.Uint16(g.data[6+i*14+12:])
		if seen[id] {
			continue
		}
		seen[id] = true
		var chosen []byte
		for _, v := range is {
			if v.id == uint32(id) {
				if chosen == nil || v.lang == g.lang {
					chosen = v.data
				}
				if v.lang == g.lang {
					break
				}
			}
		}
		if len(chosen) == 0 {
			return nil, fmt.Errorf("Missing icon image %d", id)
		}
		out = append(out, iconResource{3, id, uint16(g.lang), chosen})
	}
	return out, nil
}
