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
	digestHex        = "7fd0c87984dfaf4adf1a3e0d9faf9d8a241d9861ba30021928be676ded2fcd87"
	monteCarloDigest = "c0545212464ad3e62a0fdcc31043805b5f8f540f19202540728e7bd7fb69c68e"
	inputSize        = 64
	maxModuleSize    = 64 << 10
)

type Module struct {
	data   []byte
	kernel string
	digest [32]byte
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
	var kernel string
	switch hex.EncodeToString(digest[:]) {
	case digestHex:
		kernel = workload.WasmKernel
	case monteCarloDigest:
		kernel = workload.MonteCarloKernel
	}
	if len(data) > maxModuleSize || kernel == "" {
		return nil, errors.New("WebAssembly module does not match a pinned kernel SHA-256")
	}
	return &Module{data: data, kernel: kernel, digest: digest}, nil
}

func (m *Module) Kernel() string { return m.kernel }

func (m *Module) Digest() string { return hex.EncodeToString(m.digest[:]) }

func (m *Module) Integrity() string {
	return "sha256-" + base64.StdEncoding.EncodeToString(m.digest[:])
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
