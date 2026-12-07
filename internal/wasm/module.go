// Package wasm loads the pinned, freestanding Mandelbrot module shared by both runtimes.
package wasm

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"

	"browsercompute.local/runtime/internal/workload"
)

const (
	digestHex     = "7fd0c87984dfaf4adf1a3e0d9faf9d8a241d9861ba30021928be676ded2fcd87"
	inputSize     = 64
	maxModuleSize = 64 << 10
)

type Module struct {
	data []byte
}

func Load(path string) (*Module, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxModuleSize+1))
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	if len(data) > maxModuleSize || hex.EncodeToString(digest[:]) != digestHex {
		return nil, errors.New("WebAssembly module does not match the pinned Mandelbrot SHA-256")
	}
	return &Module{data: data}, nil
}

func (m *Module) Digest() string { return digestHex }

func (m *Module) Integrity() string {
	digest := sha256.Sum256(m.data)
	return "sha256-" + base64.StdEncoding.EncodeToString(digest[:])
}

func (m *Module) Reader() *bytes.Reader { return bytes.NewReader(m.data) }

func encode(p workload.Params) [inputSize]byte {
	var data [inputSize]byte
	for i, n := range []int{p.Width, p.Height, p.MaxIter, p.X, p.Y, p.W, p.H} {
		binary.LittleEndian.PutUint32(data[4*i:], uint32(n))
	}
	for i, n := range []float64{p.XMin, p.XMax, p.YMin, p.YMax} {
		binary.LittleEndian.PutUint64(data[32+8*i:], math.Float64bits(n))
	}
	return data
}
