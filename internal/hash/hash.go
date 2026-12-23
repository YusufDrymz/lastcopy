// Package hash fingerprints file contents. Head is a cheap way to tell files
// apart; only Full may be used to call two files the same.
package hash

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
)

const HeadSize = 64 << 10

var ErrChanged = errors.New("file changed while it was being read")

type Sum [sha256.Size]byte

func (s Sum) String() string { return hex.EncodeToString(s[:]) }

var buffers = sync.Pool{New: func() any { b := make([]byte, 1<<20); return &b }}

// Head hashes the first HeadSize bytes. For files up to that size it equals Full.
func Head(r io.Reader, size int64) (Sum, error) {
	n := min(size, HeadSize)
	h := sha256.New()
	got, err := io.CopyN(h, r, n)
	if errors.Is(err, io.EOF) {
		return Sum{}, fmt.Errorf("%w: got %d of %d bytes", ErrChanged, got, n)
	}
	if err != nil {
		return Sum{}, err
	}
	return Sum(h.Sum(nil)), nil
}

// Full hashes everything and insists on exactly size bytes. onRead may be nil.
func Full(ctx context.Context, r io.Reader, size int64, onRead func(int)) (Sum, error) {
	h := sha256.New()
	buf := buffers.Get().(*[]byte)
	defer buffers.Put(buf)

	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return Sum{}, err
		}
		n, err := r.Read(*buf)
		if n > 0 {
			h.Write((*buf)[:n])
			total += int64(n)
			if onRead != nil {
				onRead(n)
			}
			if total > size {
				return Sum{}, fmt.Errorf("%w: longer than %d bytes", ErrChanged, size)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Sum{}, err
		}
	}
	if total != size {
		return Sum{}, fmt.Errorf("%w: got %d of %d bytes", ErrChanged, total, size)
	}
	return Sum(h.Sum(nil)), nil
}

// Both returns Head and Full from a single pass.
func Both(ctx context.Context, r io.Reader, size int64, onRead func(int)) (head, full Sum, err error) {
	first := make([]byte, min(size, HeadSize))
	if n, err := io.ReadFull(r, first); errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return head, full, fmt.Errorf("%w: got %d of %d bytes", ErrChanged, n, size)
	} else if err != nil {
		return head, full, err
	}
	full, err = Full(ctx, io.MultiReader(bytes.NewReader(first), r), size, onRead)
	return sha256.Sum256(first), full, err
}
