package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
)

type box struct {
	start   int
	end     int
	typ     string
	payload int
}

func readBoxes(data []byte, start, end int) []box {
	var out []box
	for i := start; i+8 <= end; {
		size := int(binary.BigEndian.Uint32(data[i : i+4]))
		typ := string(data[i+4 : i+8])
		header := 8
		if size == 1 {
			size = int(binary.BigEndian.Uint64(data[i+8 : i+16]))
			header = 16
		}
		if size == 0 {
			size = end - i
		}
		if size < header || i+size > end {
			break
		}
		out = append(out, box{start: i, end: i + size, typ: typ, payload: i + header})
		i += size
	}
	return out
}

func find(data []byte, start, end int, typ string) (box, bool) {
	for _, item := range readBoxes(data, start, end) {
		if item.typ == typ {
			return item, true
		}
	}
	return box{}, false
}

func patchIloc(data []byte, start, end, delta int) error {
	if end-start < 8 {
		return fmt.Errorf("iloc too short")
	}
	payload := data[start:end]
	version := payload[0]
	pos := 4

	sizes := payload[pos]
	offsetSize := int(sizes >> 4)
	lengthSize := int(sizes & 0x0f)
	pos++

	bases := payload[pos]
	baseOffsetSize := int(bases >> 4)
	indexSize := 0
	if version == 1 || version == 2 {
		indexSize = int(bases & 0x0f)
	}
	pos++

	itemCount := int(binary.BigEndian.Uint16(payload[pos : pos+2]))
	pos += 2

	readN := func(n int) uint64 {
		var value uint64
		for i := 0; i < n; i++ {
			value = value<<8 | uint64(payload[pos])
			pos++
		}
		return value
	}

	for item := 0; item < itemCount; item++ {
		if version < 2 {
			pos += 2
		} else {
			pos += 4
		}
		pos += 2
		pos += indexSize

		basePos := pos
		baseOffset := readN(baseOffsetSize)
		extentCount := int(binary.BigEndian.Uint16(payload[pos : pos+2]))
		pos += 2

		if baseOffsetSize > 0 {
			baseOffset += uint64(delta)
			for i := 0; i < baseOffsetSize; i++ {
				payload[basePos+baseOffsetSize-1-i] = byte(baseOffset >> (8 * i))
			}
		}

		for extent := 0; extent < extentCount; extent++ {
			offsetPos := pos
			offset := readN(offsetSize)
			readN(lengthSize)

			if baseOffsetSize == 0 {
				offset += uint64(delta)
				for i := 0; i < offsetSize; i++ {
					payload[offsetPos+offsetSize-1-i] = byte(offset >> (8 * i))
				}
			}
		}
	}

	return nil
}

func main() {
	if len(os.Args) < 4 {
		fmt.Println("usage: heifedit <input> <output> <angle 0-3> [mirror 0-1]")
		return
	}

	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("read:", err)
		return
	}

	// Both values become bytes inside the boxes below, so they are held to
	// the ranges the format allows instead of wrapping around.
	angle, err := strconv.Atoi(os.Args[3])
	if err != nil || angle < 0 || angle > 3 {
		fmt.Println("usage: heifedit <input> <output> <angle 0-3> [mirror 0-1]")
		return
	}
	mirror := -1
	if len(os.Args) > 4 {
		mirror, err = strconv.Atoi(os.Args[4])
		if err != nil || mirror < 0 || mirror > 1 {
			fmt.Println("usage: heifedit <input> <output> <angle 0-3> [mirror 0-1]")
			return
		}
	}

	meta, ok := find(raw, 0, len(raw), "meta")
	if !ok {
		fmt.Println("no meta box")
		return
	}

	metaPayload := meta.start + 12

	pitm, ok := find(raw, metaPayload, meta.end, "pitm")
	if !ok {
		fmt.Println("no pitm box")
		return
	}
	primary := int(binary.BigEndian.Uint16(raw[pitm.payload+4 : pitm.payload+6]))
	if raw[pitm.payload] == 1 {
		primary = int(binary.BigEndian.Uint32(raw[pitm.payload+4 : pitm.payload+8]))
	}

	iprp, ok := find(raw, metaPayload, meta.end, "iprp")
	if !ok {
		fmt.Println("no iprp box")
		return
	}

	ipco, ok := find(raw, iprp.payload, iprp.end, "ipco")
	if !ok {
		fmt.Println("no ipco box")
		return
	}

	ipma, ok := find(raw, iprp.payload, iprp.end, "ipma")
	if !ok {
		fmt.Println("no ipma box")
		return
	}

	iloc, ok := find(raw, metaPayload, meta.end, "iloc")
	if !ok {
		fmt.Println("no iloc box")
		return
	}

	properties := readBoxes(raw, ipco.payload, ipco.end)
	newIndex := len(properties) + 1

	if angle > 3 {
		fmt.Println("usage: heifedit <input> <output> <angle 0-3> [mirror 0-1]")
		return
	}
	inserted := []byte{0, 0, 0, 9, 'i', 'r', 'o', 't', byte(angle)}
	if mirror >= 0 {
		if mirror > 1 {
			fmt.Println("usage: heifedit <input> <output> <angle 0-3> [mirror 0-1]")
			return
		}
		inserted = append(inserted, 0, 0, 0, 9, 'i', 'm', 'i', 'r', byte(mirror))
		newIndex = len(properties) + 2
	}

	newIpco := append([]byte{}, raw[ipco.start:ipco.end]...)
	binary.BigEndian.PutUint32(newIpco[0:4], uint32(len(newIpco)+len(inserted)))
	newIpco = append(newIpco, inserted...)

	ipmaRaw := raw[ipma.start:ipma.end]
	ipmaVersion := ipmaRaw[8]
	ipmaFlags := ipmaRaw[11]
	entryCount := int(binary.BigEndian.Uint32(ipmaRaw[12:16]))
	pos := 16

	newIpma := append([]byte{}, ipmaRaw[:16]...)
	for entry := 0; entry < entryCount; entry++ {
		idSize := 2
		if ipmaVersion >= 1 {
			idSize = 4
		}

		itemIDBytes := ipmaRaw[pos : pos+idSize]
		var itemID int
		if idSize == 2 {
			itemID = int(binary.BigEndian.Uint16(itemIDBytes))
		} else {
			itemID = int(binary.BigEndian.Uint32(itemIDBytes))
		}
		newIpma = append(newIpma, itemIDBytes...)
		pos += idSize

		count := int(ipmaRaw[pos])
		assocSize := 1
		if ipmaFlags&1 != 0 {
			assocSize = 2
		}
		start := pos
		end := pos + 1 + count*assocSize

		if itemID == primary {
			newIpma = append(newIpma, byte(count+1))
			newIpma = append(newIpma, ipmaRaw[start+1:end]...)
			newIpma = append(newIpma, byte(0x80|newIndex))
		} else {
			newIpma = append(newIpma, ipmaRaw[start:end]...)
		}
		pos = end
	}

	binary.BigEndian.PutUint32(newIpma[0:4], uint32(len(newIpma)))

	newIprp := append([]byte{}, raw[iprp.start:iprp.end]...)
	grow := len(newIpco) - (ipco.end - ipco.start) + len(newIpma) - (ipma.end - ipma.start)
	binary.BigEndian.PutUint32(newIprp[0:4], uint32(len(newIprp)+grow))

	var rebuiltIprp []byte
	rebuiltIprp = append(rebuiltIprp, newIprp[:ipco.start-iprp.start]...)
	rebuiltIprp = append(rebuiltIprp, newIpco...)
	rebuiltIprp = append(rebuiltIprp, raw[ipco.end:ipma.start]...)
	rebuiltIprp = append(rebuiltIprp, newIpma...)
	rebuiltIprp = append(rebuiltIprp, raw[ipma.end:iprp.end]...)

	newMeta := append([]byte{}, raw[meta.start:meta.end]...)
	binary.BigEndian.PutUint32(newMeta[0:4], uint32(len(newMeta)+grow))

	var rebuiltMeta []byte
	rebuiltMeta = append(rebuiltMeta, newMeta[:iprp.start-meta.start]...)
	rebuiltMeta = append(rebuiltMeta, rebuiltIprp...)
	rebuiltMeta = append(rebuiltMeta, raw[iprp.end:meta.end]...)

	if err := patchIloc(rebuiltMeta, iloc.payload-meta.start, iloc.end-meta.start, grow); err != nil {
		fmt.Println("iloc:", err)
		return
	}

	var output []byte
	output = append(output, raw[:meta.start]...)
	output = append(output, rebuiltMeta...)
	output = append(output, raw[meta.end:]...)

	if err := os.WriteFile(os.Args[2], output, 0o644); err != nil {
		fmt.Println("write:", err)
		return
	}

	fmt.Printf("wrote %s: %d bytes, delta %d, property %d on item %d\n", os.Args[2], len(output), grow, newIndex, primary)
}
