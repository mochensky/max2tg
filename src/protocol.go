package src

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"github.com/pierrec/lz4/v4"
	"github.com/vmihailenco/msgpack/v5"
)

const (
	protocolVersion      = 10
	frameHeaderSize      = 10
	compressionThreshold = 32
	maxFrameLength       = 1<<24 - 1
	maxSeq               = 32767
)

type MaxID int64

func init() {
	msgpack.RegisterExtEncoder(1, MaxID(0), func(_ *msgpack.Encoder, v reflect.Value) ([]byte, error) {
		return encodeMsgpack(v.Int())
	})
	msgpack.RegisterExtDecoder(1, MaxID(0), func(d *msgpack.Decoder, v reflect.Value, _ int) error {
		value, err := d.DecodeInt64()
		if err != nil {
			return err
		}
		v.SetInt(value)
		return nil
	})
}

func toMaxIDs(ids []int) []MaxID {
	result := make([]MaxID, len(ids))
	for i, id := range ids {
		result[i] = MaxID(id)
	}
	return result
}

type orderedField struct {
	Key   string
	Value interface{}
}

type orderedMap []orderedField

func (m orderedMap) EncodeMsgpack(enc *msgpack.Encoder) error {
	if err := enc.EncodeMapLen(len(m)); err != nil {
		return err
	}
	for _, field := range m {
		if err := enc.EncodeString(field.Key); err != nil {
			return err
		}
		if err := enc.Encode(field.Value); err != nil {
			return err
		}
	}
	return nil
}

func (m orderedMap) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, field := range m {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(field.Key)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(field.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func encodeMsgpack(value interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.UseCompactInts(true)
	enc.UseCompactFloats(true)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeMsgpack(data []byte) (interface{}, error) {
	dec := msgpack.NewDecoder(bytes.NewReader(data))
	dec.SetMapDecoder(func(d *msgpack.Decoder) (interface{}, error) {
		return d.DecodeUntypedMap()
	})
	value, err := dec.DecodeInterface()
	if err != nil {
		return nil, err
	}
	return normalizeValue(value), nil
}

func normalizeValue(value interface{}) interface{} {
	switch v := value.(type) {
	case map[interface{}]interface{}:
		result := make(map[string]interface{}, len(v))
		for key, item := range v {
			result[normalizeKey(key)] = normalizeValue(item)
		}
		return result
	case map[string]interface{}:
		for key, item := range v {
			v[key] = normalizeValue(item)
		}
		return v
	case []interface{}:
		for i, item := range v {
			v[i] = normalizeValue(item)
		}
		return v
	case *MaxID:
		if v == nil {
			return int64(0)
		}
		return int64(*v)
	case MaxID:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case int:
		return int64(v)
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		return int64(v)
	case uint:
		return int64(v)
	case float32:
		return float64(v)
	}
	return value
}

func normalizeKey(key interface{}) string {
	switch k := normalizeValue(key).(type) {
	case string:
		return k
	case int64:
		return strconv.FormatInt(k, 10)
	case []byte:
		return string(k)
	default:
		return fmt.Sprint(k)
	}
}

const (
	lz4MinMatch     = 4
	lz4LastLiterals = 5
	lz4MFLimit      = 12
	lz4MinInput     = 13
	lz4MaxDistance  = 65535
	lz4MLMask       = 15
	lz4RunMask      = 15
	lz4HashSize     = 8192
	lz4SkipTrigger  = 6
)

func lz4Read32(data []byte, pos int) uint32 {
	var value uint32
	for i := 0; i < 4; i++ {
		if pos+i >= 0 && pos+i < len(data) {
			value |= uint32(data[pos+i]) << (8 * i)
		}
	}
	return value
}

func lz4Hash(data []byte, pos int) int {
	return int(lz4Read32(data, pos)*2654435761>>19) & (lz4HashSize - 1)
}

func lz4WriteLiterals(dst []byte, out int, src []byte, start, end int) int {
	length := end - start
	if length >= lz4RunMask {
		dst[out] = 0xf0
		out++
		rest := length - lz4RunMask
		for ; rest >= 255; rest -= 255 {
			dst[out] = 255
			out++
		}
		dst[out] = byte(rest)
		out++
	} else {
		dst[out] = byte(length << 4)
		out++
	}
	out += copy(dst[out:], src[start:end])
	return out
}

func compressBlock(src []byte) []byte {
	size := len(src)
	dst := make([]byte, size+size/255+16)
	table := make([]int, lz4HashSize)
	matchLimit := size - lz4MFLimit
	literalLimit := size - lz4LastLiterals

	if size < lz4MinInput {
		return dst[:lz4WriteLiterals(dst, 0, src, 0, size)]
	}

	pos, anchor, out := 0, 0, 0
	table[lz4Hash(src, pos)] = pos
	pos++
	nextHash := lz4Hash(src, pos)

	for {
		var match int
		forward, step, attempts := pos, 1, 64
		for {
			hash := nextHash
			pos = forward
			forward += step
			step = attempts >> lz4SkipTrigger
			attempts++
			if forward > matchLimit {
				return dst[:lz4WriteLiterals(dst, out, src, anchor, size)]
			}
			match = table[hash]
			table[hash] = pos
			nextHash = lz4Hash(src, forward)
			if match+lz4MaxDistance >= pos && lz4Read32(src, match) == lz4Read32(src, pos) {
				break
			}
		}

		for pos > anchor && match > 0 && src[pos-1] == src[match-1] {
			pos--
			match--
		}

		literals := pos - anchor
		token := out
		out++
		if literals >= lz4RunMask {
			dst[token] = 0xf0
			rest := literals - lz4RunMask
			for ; rest >= 255; rest -= 255 {
				dst[out] = 255
				out++
			}
			dst[out] = byte(rest)
			out++
		} else {
			dst[token] = byte(literals << 4)
		}
		out += copy(dst[out:out+literals], src[anchor:pos])

		for {
			offset := pos - match
			dst[out] = byte(offset)
			dst[out+1] = byte(offset >> 8)
			out += 2

			length := 0
			for pos+lz4MinMatch+length < literalLimit && src[pos+lz4MinMatch+length] == src[match+lz4MinMatch+length] {
				length++
			}
			pos += lz4MinMatch + length

			if length >= lz4MLMask {
				dst[token] |= lz4MLMask
				length -= lz4MLMask
				for ; length >= 510; length -= 510 {
					dst[out] = 255
					dst[out+1] = 255
					out += 2
				}
				if length >= 255 {
					length -= 255
					dst[out] = 255
					out++
				}
				dst[out] = byte(length)
				out++
			} else {
				dst[token] |= byte(length)
			}

			anchor = pos
			if pos > matchLimit {
				return dst[:lz4WriteLiterals(dst, out, src, anchor, size)]
			}

			table[lz4Hash(src, pos-2)] = pos - 2
			match = table[lz4Hash(src, pos)]
			table[lz4Hash(src, pos)] = pos
			if match+lz4MaxDistance >= pos && lz4Read32(src, match) == lz4Read32(src, pos) {
				token = out
				out++
				dst[token] = 0
				continue
			}
			pos++
			nextHash = lz4Hash(src, pos)
			break
		}
	}
}

func compressPayload(data []byte) ([]byte, byte) {
	compressed := compressBlock(data)
	ratio := (len(data) + len(compressed) - 1) / len(compressed)
	if ratio > 255 {
		ratio = 255
	}
	return compressed, byte(ratio)
}

func encodeFrame(cmd, seq, opcode int, payload interface{}) ([]byte, error) {
	var body []byte
	if payload != nil {
		encoded, err := encodeMsgpack(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to encode payload: %w", err)
		}
		body = encoded
	}

	var flags byte
	if len(body) > compressionThreshold {
		compressed, ratio := compressPayload(body)
		if ratio > 0 {
			body = compressed
			flags = ratio
		}
	}

	if len(body) > maxFrameLength {
		return nil, fmt.Errorf("payload is too large: %d bytes", len(body))
	}

	frame := make([]byte, frameHeaderSize+len(body))
	frame[0] = protocolVersion
	frame[1] = byte(cmd)
	binary.BigEndian.PutUint16(frame[2:4], uint16(int16(seq)))
	binary.BigEndian.PutUint16(frame[4:6], uint16(int16(opcode)))
	frame[6] = flags
	frame[7] = byte(len(body) >> 16)
	frame[8] = byte(len(body) >> 8)
	frame[9] = byte(len(body))
	copy(frame[frameHeaderSize:], body)
	return frame, nil
}

func decodeFrame(frame []byte) (WebSocketPayload, error) {
	if len(frame) < frameHeaderSize {
		return nil, fmt.Errorf("frame is too short: %d bytes", len(frame))
	}

	result := WebSocketPayload{
		"ver":    int(frame[0]),
		"cmd":    int(frame[1]),
		"seq":    int(int16(binary.BigEndian.Uint16(frame[2:4]))),
		"opcode": int(int16(binary.BigEndian.Uint16(frame[4:6]))),
	}

	if frame[0] != protocolVersion {
		protocolLog.Warnf("Unexpected protocol version %d for opcode %d", frame[0], result["opcode"])
	}

	length := int(frame[7])<<16 | int(frame[8])<<8 | int(frame[9])
	if length == 0 {
		return result, nil
	}
	if len(frame) != frameHeaderSize+length {
		return nil, fmt.Errorf("invalid frame length: header %d, actual %d", length, len(frame)-frameHeaderSize)
	}

	body := frame[frameHeaderSize:]
	if ratio := int(frame[6]); ratio > 0 {
		decompressed := make([]byte, length*ratio)
		n, err := lz4.UncompressBlock(body, decompressed)
		if err != nil {
			return nil, fmt.Errorf("failed to decompress payload: %w", err)
		}
		body = decompressed[:n]
	}

	payload, err := decodeMsgpack(body)
	if err != nil {
		return nil, fmt.Errorf("failed to decode payload: %w", err)
	}
	result["payload"] = payload
	return result, nil
}
