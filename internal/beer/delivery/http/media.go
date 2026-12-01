package http

import (
	"errors"
	"io"
)

// byteReaderAt adapta um []byte para image.DecodeConfig (que espera io.ReaderAt).
type byteReaderAt struct {
	data []byte
	off  int64
}

func (b *byteReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || int64(len(b.data)) < off {
		return 0, errors.New("invalid offset")
	}
	n := copy(p, b.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (b *byteReaderAt) Read(p []byte) (int, error) {
	if b.off < 0 || int64(len(b.data)) < b.off {
		return 0, errors.New("invalid offset")
	}
	n := copy(p, b.data[b.off:])
	b.off += int64(n)
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
