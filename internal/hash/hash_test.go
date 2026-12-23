package hash

import (
	"bytes"
	"context"
	"crypto/sha256"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHeadEqualsFullForSmallFiles(t *testing.T) {
	for _, n := range []int{1, 100, HeadSize} {
		data := bytes.Repeat([]byte{7}, n)
		head, err := Head(bytes.NewReader(data), int64(n))
		require.NoError(t, err)
		full, err := Full(context.Background(), bytes.NewReader(data), int64(n), nil)
		require.NoError(t, err)
		require.Equal(t, full, head)
		require.Equal(t, Sum(sha256.Sum256(data)), full)
	}
}

func TestFullRejectsUnexpectedLength(t *testing.T) {
	data := make([]byte, 3<<20)
	for _, size := range []int64{int64(len(data)) - 1, int64(len(data)) + 1} {
		_, err := Full(context.Background(), bytes.NewReader(data), size, nil)
		require.ErrorIs(t, err, ErrChanged)
	}
	_, err := Head(bytes.NewReader(data[:10]), 20)
	require.ErrorIs(t, err, ErrChanged)
}

func TestBothMatchesSeparatePasses(t *testing.T) {
	data := make([]byte, HeadSize*3+17)
	for i := range data {
		data[i] = byte(i * 31)
	}
	var read int
	head, full, err := Both(context.Background(), bytes.NewReader(data), int64(len(data)), func(n int) { read += n })
	require.NoError(t, err)
	require.Equal(t, len(data), read)
	wantHead, _ := Head(bytes.NewReader(data), int64(len(data)))
	require.Equal(t, wantHead, head)
	require.Equal(t, Sum(sha256.Sum256(data)), full)

	_, _, err = Both(context.Background(), bytes.NewReader(data[:5]), 10, nil)
	require.ErrorIs(t, err, ErrChanged)
}
