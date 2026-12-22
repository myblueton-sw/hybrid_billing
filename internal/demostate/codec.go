package demostate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

const MaxBytes = 64 << 20

var ErrInvalid = errors.New("invalid demo checkpoint")

type Fields func(any) []any

type Codec struct {
	buf     bytes.Buffer
	reading bool
	refs    []reflect.Value
	seen    map[any]uint64
	budget  uint64
	err     error
}

func Writer() *Codec { return &Codec{seen: make(map[any]uint64), budget: MaxBytes * 3} }
func Reader(data []byte) *Codec {
	c := &Codec{reading: true, budget: MaxBytes * 3}
	if len(data) > MaxBytes {
		c.err = ErrInvalid
	} else {
		c.buf = *bytes.NewBuffer(data)
	}
	return c
}
func (c *Codec) Reading() bool { return c.reading }
func (c *Codec) Finish() ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	if c.reading && c.buf.Len() != 0 || c.buf.Len() > MaxBytes {
		return nil, ErrInvalid
	}
	return c.buf.Bytes(), nil
}
func (c *Codec) Fields(private Fields, values ...any) error {
	for _, p := range values {
		if c.err != nil {
			return c.err
		}
		c.walk(reflect.ValueOf(p).Elem(), private, 0)
	}
	return c.err
}
func (c *Codec) number(x uint64) uint64 {
	if c.err != nil {
		return 0
	}
	if !c.reading {
		var b [10]byte
		n := binary.PutUvarint(b[:], x)
		if c.buf.Len()+n > MaxBytes {
			c.err = ErrInvalid
			return 0
		}
		c.buf.Write(b[:n])
		return x
	}
	n, e := binary.ReadUvarint(&c.buf)
	if e != nil {
		c.err = ErrInvalid
		return 0
	}
	return n
}
func (c *Codec) block(b []byte) []byte {
	n := c.number(uint64(len(b)))
	if n > MaxBytes || c.reading && n > uint64(c.buf.Len()) {
		c.err = ErrInvalid
		return nil
	}
	if !c.reading {
		if c.buf.Len()+len(b) > MaxBytes {
			c.err = ErrInvalid
			return nil
		}
		c.buf.Write(b)
		return b
	}
	return c.buf.Next(int(n))
}
func (c *Codec) text(s string) string { return string(c.block([]byte(s))) }
func (c *Codec) allocate(n uint64, size uintptr) bool {
	if n > MaxBytes || n > c.budget/(uint64(size)+1) {
		c.err = ErrInvalid
		return false
	}
	c.budget -= n * (uint64(size) + 1)
	return true
}
func (c *Codec) walk(v reflect.Value, private Fields, depth int) {
	if c.err != nil {
		return
	}
	if depth > 256 || c.buf.Len() > MaxBytes {
		c.err = ErrInvalid
		return
	}
	t := v.Type()
	switch x := v.Addr().Interface().(type) {
	case *time.Time:
		if c.reading {
			b := c.block(nil)
			if c.err == nil {
				c.err = x.UnmarshalBinary(b)
				*x = x.UTC()
			}
		} else {
			b, e := x.MarshalBinary()
			if e != nil {
				c.err = e
				return
			}
			c.block(b)
		}
		return
	case **time.Location:
		name := ""
		if *x != nil {
			name = (*x).String()
		}
		name = c.text(name)
		if c.reading && c.err == nil {
			*x = nil
			if name != "" {
				*x, c.err = time.LoadLocation(name)
			}
		}
		return
	case *big.Int:
		if c.reading {
			v := c.text("")
			if len(v) > 65536 {
				c.err = ErrInvalid
				return
			}
			if _, ok := x.SetString(v, 10); !ok {
				c.err = ErrInvalid
			}
		} else {
			c.text(x.String())
		}
		return
	case *exact.Fraction:
		s := ""
		if x.Valid() {
			s = x.Text()
		}
		s = c.text(s)
		if c.reading && c.err == nil {
			*x = exact.Fraction{}
			if s != "" {
				if len(s) > 65536 || strings.Trim(s, "0123456789-/") != "" {
					c.err = ErrInvalid
					return
				}
				q, ok := new(big.Rat).SetString(s)
				if !ok || q.RatString() != s {
					c.err = ErrInvalid
					return
				}
				a, _ := exact.Units(q.Num(), 0)
				b, _ := exact.Units(q.Denom(), 0)
				*x, ok = a.Over(b)
				if !ok {
					c.err = ErrInvalid
				}
			}
		}
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		var n uint64
		if v.Bool() {
			n = 1
		}
		n = c.number(n)
		if n > 1 {
			c.err = ErrInvalid
		}
		if c.reading {
			v.SetBool(n == 1)
		}
	case reflect.String:
		s := c.text(v.String())
		if c.reading {
			v.SetString(s)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n := int64(c.number(uint64(v.Int())))
		if v.OverflowInt(n) {
			c.err = ErrInvalid
		} else if c.reading {
			v.SetInt(n)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n := c.number(v.Uint())
		if v.OverflowUint(n) {
			c.err = ErrInvalid
		} else if c.reading {
			v.SetUint(n)
		}
	case reflect.Pointer:
		if c.reading {
			id := c.number(0)
			if id == 0 {
				v.SetZero()
				return
			}
			if id <= uint64(len(c.refs)) {
				p := c.refs[id-1]
				if p.Type() != t {
					c.err = ErrInvalid
					return
				}
				v.Set(p)
				return
			}
			if id != uint64(len(c.refs))+1 || !c.allocate(1, t.Elem().Size()+32) {
				c.err = ErrInvalid
				return
			}
			v.Set(reflect.New(t.Elem()))
			c.refs = append(c.refs, reflect.ValueOf(v.Interface()))
		} else {
			if v.IsNil() {
				c.number(0)
				return
			}
			p := v.Interface()
			if id, ok := c.seen[p]; ok {
				c.number(id)
				return
			}
			c.seen[p] = c.number(uint64(len(c.seen)) + 1)
		}
		c.walk(v.Elem(), private, depth+1)
	case reflect.Struct:
		if private != nil {
			if fields := private(v.Addr().Interface()); fields != nil {
				for _, f := range fields {
					c.walk(reflect.ValueOf(f).Elem(), private, depth+1)
				}
				return
			}
		}
		for i := 0; i < v.NumField(); i++ {
			if !v.Field(i).CanInterface() {
				c.err = fmt.Errorf("%w: unsupported %v.%s", ErrInvalid, t, t.Field(i).Name)
				return
			}
			c.walk(v.Field(i), private, depth+1)
			if c.err != nil {
				return
			}
		}
	case reflect.Array:
		for i := 0; i < v.Len() && c.err == nil; i++ {
			c.walk(v.Index(i), private, depth+1)
		}
	case reflect.Map, reflect.Slice:
		var length uint64
		if !v.IsNil() {
			length = uint64(v.Len()) + 1
		}
		length = c.number(length)
		if length == 0 {
			if c.reading {
				v.SetZero()
			}
			return
		}
		n := length - 1
		if v.Kind() == reflect.Map {
			if !c.allocate(n, t.Key().Size()+t.Elem().Size()+48) {
				return
			}
			if c.reading {
				v.Set(reflect.MakeMapWithSize(t, int(n)))
				for i := uint64(0); i < n && c.err == nil; i++ {
					k, e := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
					c.walk(k, private, depth+1)
					c.walk(e, private, depth+1)
					if v.MapIndex(k).IsValid() {
						c.err = ErrInvalid
						return
					}
					v.SetMapIndex(k, e)
				}
			} else {
				it := v.MapRange()
				for it.Next() && c.err == nil {
					k, e := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
					k.SetIterKey(it)
					e.SetIterValue(it)
					c.walk(k, private, depth+1)
					c.walk(e, private, depth+1)
				}
			}
			return
		}
		if !c.allocate(n, t.Elem().Size()) {
			return
		}
		if c.reading {
			v.Set(reflect.MakeSlice(t, int(n), int(n)))
		}
		if t.Elem().Kind() == reflect.Uint8 {
			if c.reading {
				_, c.err = io.ReadFull(&c.buf, v.Bytes())
			} else {
				c.buf.Write(v.Bytes())
			}
			return
		}
		for i := 0; i < int(n) && c.err == nil; i++ {
			c.walk(v.Index(i), private, depth+1)
		}
	default:
		c.err = fmt.Errorf("%w: unsupported %v", ErrInvalid, t)
	}
}
