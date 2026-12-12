package compression

import (
	"bytes"
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompressionIsAlgorithmSupportedKnownValues(t *testing.T) {
	// Arrange: expected support flags for known algorithms
	cases := []struct {
		name      string
		algorithm Algorithm
		expected  bool
	}{
		{"ZSTD_Supported", AlgorithmZstd, true},
		{"LZ4_Supported", AlgorithmLz4, true},
		{"Snappy_Supported", AlgorithmSnappy, true},
		{"Zlib_Supported", AlgorithmZlib, true},
		{"None_NotSupported", AlgorithmNone, false},
		{"Unknown_NotSupported", Algorithm(999), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := IsAlgorithmSupported(tc.algorithm)

			// Assert
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestCompressionGetSupportedAlgorithmsExpectedList(t *testing.T) {
	// Arrange
	// Act
	algs := GetSupportedAlgorithms()

	// Assert
	assert.Equal(t, []Algorithm{AlgorithmZstd, AlgorithmLz4, AlgorithmSnappy, AlgorithmZlib}, algs)
}

func TestCompressionGetAlgorithmNameKnownAndUnknown(t *testing.T) {
	// Arrange
	cases := []struct {
		algorithm Algorithm
		expected  string
	}{
		{AlgorithmZstd, "zstd"},
		{AlgorithmLz4, "lz4"},
		{AlgorithmSnappy, "snappy"},
		{AlgorithmZlib, "zlib"},
		{AlgorithmNone, "none"},
		{Algorithm(999), "unknown"},
	}

	for _, tc := range cases {
		t.Run(tc.expected, func(t *testing.T) {
			// Act
			name := GetAlgorithmName(tc.algorithm)

			// Assert
			assert.Equal(t, tc.expected, name)
		})
	}
}

func TestCompressionMapCompressionLevelMappings(t *testing.T) {
	// Arrange
	cases := []struct {
		name     string
		alg      Algorithm
		level    Level
		expected MappedLevel
	}{
		{"Zstd_Default", AlgorithmZstd, LevelDefault, MappedLevel{Level: mapLevelZstd(LevelDefault), UseHighCompression: false}},
		{"Lz4_High", AlgorithmLz4, LevelHighRate, MappedLevel{Level: 9, UseHighCompression: true}},
		{"Snappy_Balanced", AlgorithmSnappy, LevelBalanced, MappedLevel{Level: 0, UseHighCompression: false}},
		{"Zlib_Balanced", AlgorithmZlib, LevelBalanced, MappedLevel{Level: 6, UseHighCompression: false}},
		{"None_Default", AlgorithmNone, LevelDefault, MappedLevel{Level: 0, UseHighCompression: false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			mapped := MapCompressionLevel(tc.alg, tc.level)

			// Assert
			assert.Equal(t, tc.expected, mapped)
		})
	}
}

func TestCompressionCompressNoneInvalidParam(t *testing.T) {
	// Arrange
	input := []byte("invalid")

	// Act
	_, code := Compress(AlgorithmNone, input, LevelDefault)

	// Assert
	assert.Equal(t, ErrorCodeInvalidParam, code)
}

func TestCompressionCompressWithRawLevelSnappyNotSupported(t *testing.T) {
	// Arrange
	input := []byte("snappy raw level")

	// Act
	_, code := CompressWithRawLevel(AlgorithmSnappy, input, 1)

	// Assert
	assert.Equal(t, ErrorCodeNotSupport, code)
}

func TestCompressionDecompressInvalidParam(t *testing.T) {
	// Arrange
	input := []byte("payload")

	// Act
	_, codeNone := Decompress(AlgorithmNone, input, 0)
	_, codeUnknown := Decompress(Algorithm(999), input, 0)
	_, codeLz4 := Decompress(AlgorithmLz4, input, 0)
	_, codeZlib := Decompress(AlgorithmZlib, input, 0)

	// Assert
	assert.Equal(t, ErrorCodeInvalidParam, codeNone)
	assert.Equal(t, ErrorCodeNotSupport, codeUnknown)
	assert.Equal(t, ErrorCodeInvalidParam, codeLz4)
	assert.Equal(t, ErrorCodeInvalidParam, codeZlib)
}

func TestCompressionRoundTripZstd(t *testing.T) {
	// Arrange: highly compressible payload
	input := bytes.Repeat([]byte("zstd-"), 2048)

	// Act
	compressed, code := Compress(AlgorithmZstd, input, LevelBalanced)
	require.Equal(t, ErrorCodeOk, code)
	decompressed, code := Decompress(AlgorithmZstd, compressed, len(input))
	require.Equal(t, ErrorCodeOk, code)

	// Assert
	assert.Equal(t, input, decompressed)
	assert.Less(t, len(compressed), len(input))
}

func TestCompressionRoundTripLz4(t *testing.T) {
	// Arrange: highly compressible payload
	input := bytes.Repeat([]byte("lz4-"), 2048)

	// Act
	compressed, code := Compress(AlgorithmLz4, input, LevelBalanced)
	require.Equal(t, ErrorCodeOk, code)
	decompressed, code := Decompress(AlgorithmLz4, compressed, len(input))
	require.Equal(t, ErrorCodeOk, code)

	// Assert
	assert.Equal(t, input, decompressed)
}

func TestCompressionRoundTripSnappy(t *testing.T) {
	// Arrange: highly compressible payload
	input := bytes.Repeat([]byte("snappy-"), 2048)

	// Act
	compressed, code := Compress(AlgorithmSnappy, input, LevelBalanced)
	require.Equal(t, ErrorCodeOk, code)
	decompressed, code := Decompress(AlgorithmSnappy, compressed, 0)
	require.Equal(t, ErrorCodeOk, code)

	// Assert
	assert.Equal(t, input, decompressed)
}

func TestCompressionRoundTripZlib(t *testing.T) {
	// Arrange: highly compressible payload
	input := bytes.Repeat([]byte("zlib-"), 2048)

	// Act
	compressed, code := Compress(AlgorithmZlib, input, LevelBalanced)
	require.Equal(t, ErrorCodeOk, code)
	decompressed, code := Decompress(AlgorithmZlib, compressed, len(input))
	require.Equal(t, ErrorCodeOk, code)

	// Assert
	assert.Equal(t, input, decompressed)
	assert.Less(t, len(compressed), len(input))
}

// buildCompressionTestPayload returns size bytes of compressible text. A fixed sequence
// is used so that the tests do not depend on random data.
func buildCompressionTestPayload(size int) []byte {
	payload := make([]byte, size)
	state := uint32(0x12345678)
	for i := range payload {
		state = state*1103515245 + 12345
		payload[i] = byte('0' + (state>>16)&7)
	}
	return payload
}

// statefulDecompressionAlgorithms are the algorithms whose decoder carries state
// from one decoded stream to the next.
var statefulDecompressionAlgorithms = []struct {
	name      string
	algorithm Algorithm
}{
	{"Zstd", AlgorithmZstd},
	{"Zlib", AlgorithmZlib},
}

func TestCompressionDecompressEmptyInputReturnsEmpty(t *testing.T) {
	// Arrange
	// Act
	output, code := Decompress(AlgorithmZstd, nil, 0)

	// Assert
	assert.Equal(t, ErrorCodeOk, code)
	assert.NotNil(t, output)
	assert.Empty(t, output)
}

func TestCompressionDecompressRepeatedCallsKeepEarlierResults(t *testing.T) {
	// Arrange: two payloads are compressed once and decoded alternately
	first := buildCompressionTestPayload(4096)
	second := bytes.Repeat([]byte("second-"), 600)
	for _, tc := range statefulDecompressionAlgorithms {
		t.Run(tc.name, func(t *testing.T) {
			firstCompressed, code := Compress(tc.algorithm, first, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)
			secondCompressed, code := Compress(tc.algorithm, second, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)

			// Act: every result is kept until all calls are done
			var outputs [][]byte
			for round := 0; round < 8; round++ {
				output, code := Decompress(tc.algorithm, firstCompressed, len(first))
				require.Equal(t, ErrorCodeOk, code)
				outputs = append(outputs, output)
				output, code = Decompress(tc.algorithm, secondCompressed, len(second))
				require.Equal(t, ErrorCodeOk, code)
				outputs = append(outputs, output)
			}

			// Assert: a later decode must not write into the data of an earlier one
			for i, output := range outputs {
				expected := first
				if i%2 == 1 {
					expected = second
				}
				assert.Equal(t, expected, output)
			}
		})
	}
}

func TestCompressionDecompressSizeMismatchRejected(t *testing.T) {
	// Arrange: the stream holds 8192 bytes, the expected size does not match it
	exact := buildCompressionTestPayload(8192)
	cases := []struct {
		name         string
		algorithm    Algorithm
		originalSize int
	}{
		{"Zstd_ExpectedSizeTooLarge", AlgorithmZstd, len(exact) + 1},
		{"Zstd_ExpectedSizeTooSmall", AlgorithmZstd, len(exact) - 1},
		{"Zlib_ExpectedSizeTooLarge", AlgorithmZlib, len(exact) + 1},
		{"Zlib_ExpectedSizeTooSmall", AlgorithmZlib, len(exact) - 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compressed, code := Compress(tc.algorithm, exact, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)

			// Act
			output, code := Decompress(tc.algorithm, compressed, tc.originalSize)

			// Assert
			assert.Equal(t, ErrorCodeOperation, code)
			assert.Nil(t, output)
		})
	}
}

func TestCompressionDecompressDamagedStreamThenValidStream(t *testing.T) {
	// Arrange: a valid stream and a copy with one flipped byte in the middle
	payload := buildCompressionTestPayload(8192)
	for _, tc := range statefulDecompressionAlgorithms {
		t.Run(tc.name, func(t *testing.T) {
			compressed, code := Compress(tc.algorithm, payload, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)
			damaged := bytes.Clone(compressed)
			damaged[len(damaged)/2] ^= 0xff

			// Act: the damaged stream is decoded first, then the valid one
			_, codeDamaged := Decompress(tc.algorithm, damaged, len(payload))
			output, code := Decompress(tc.algorithm, compressed, len(payload))

			// Assert: the damaged stream is rejected and the next call still decodes
			assert.Equal(t, ErrorCodeOperation, codeDamaged)
			require.Equal(t, ErrorCodeOk, code)
			assert.Equal(t, payload, output)
		})
	}
}

func TestCompressionDecompressConcurrentCalls(t *testing.T) {
	// Arrange: 8 goroutines decode 200 messages each, so decoders are taken from and
	// returned to the pool while other goroutines hold theirs
	const goroutines = 8
	const iterations = 200
	payload := buildCompressionTestPayload(2048)
	for _, tc := range statefulDecompressionAlgorithms {
		t.Run(tc.name, func(t *testing.T) {
			compressed, code := Compress(tc.algorithm, payload, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)

			// Act: every goroutine counts its own failures, so nothing is shared
			failures := make([]int32, goroutines)
			var wg sync.WaitGroup
			for g := 0; g < goroutines; g++ {
				wg.Add(1)
				go func(index int) {
					defer wg.Done()
					for i := 0; i < iterations; i++ {
						output, code := Decompress(tc.algorithm, compressed, len(payload))
						if code != ErrorCodeOk || !bytes.Equal(output, payload) {
							failures[index]++
						}
					}
				}(g)
			}
			wg.Wait()

			// Assert
			for _, count := range failures {
				assert.Zero(t, count)
			}
		})
	}
}

func TestCompressionDecompressReusesDecoders(t *testing.T) {
	// Arrange: a bound has room for the output and for what the standard library
	// allocates per call, also under the race detector, which moves some of it to the
	// heap. A decoder created per call allocates 5 KB (zstd) and 43 KB (zlib).
	cases := []struct {
		name            string
		algorithm       Algorithm
		maxBytesPerCall uint64
	}{
		{"Zstd", AlgorithmZstd, 3072},
		{"Zlib", AlgorithmZlib, 24576},
	}
	const calls = 200
	payload := buildCompressionTestPayload(1024)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compressed, code := Compress(tc.algorithm, payload, LevelBalanced)
			require.Equal(t, ErrorCodeOk, code)
			// The first call creates the decoder, the measured calls reuse it.
			_, code = Decompress(tc.algorithm, compressed, len(payload))
			require.Equal(t, ErrorCodeOk, code)

			// Act
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for i := 0; i < calls; i++ {
				output, code := Decompress(tc.algorithm, compressed, len(payload))
				if code != ErrorCodeOk || !bytes.Equal(output, payload) {
					t.Fatalf("Decompress() call %d: code = %v, output equal = %t", i, code, bytes.Equal(output, payload))
				}
			}
			runtime.ReadMemStats(&after)

			// Assert
			assert.LessOrEqual(t, (after.TotalAlloc-before.TotalAlloc)/calls, tc.maxBytesPerCall)
		})
	}
}

func TestCompressionDecompressZstdAutoDetectSize(t *testing.T) {
	// Arrange: originalSize 0 asks the decoder for the size of the stream
	payload := buildCompressionTestPayload(4096)
	compressed, code := Compress(AlgorithmZstd, payload, LevelBalanced)
	require.Equal(t, ErrorCodeOk, code)

	// Act
	output, code := Decompress(AlgorithmZstd, compressed, 0)

	// Assert
	require.Equal(t, ErrorCodeOk, code)
	assert.Equal(t, payload, output)
}

func BenchmarkDecompress(b *testing.B) {
	// 1KB is the message size at which the receiver of the bus benchmark is busiest,
	// 300KB is the largest message of that benchmark.
	for _, tc := range statefulDecompressionAlgorithms {
		for _, size := range []int{1024, 307200} {
			b.Run(fmt.Sprintf("%s_%d", tc.name, size), func(b *testing.B) {
				// Arrange
				payload := buildCompressionTestPayload(size)
				compressed, code := Compress(tc.algorithm, payload, LevelBalanced)
				if code != ErrorCodeOk {
					b.Fatalf("Compress() code = %v", code)
				}

				// Act
				b.SetBytes(int64(size))
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, code := Decompress(tc.algorithm, compressed, size); code != ErrorCodeOk {
						b.Fatalf("Decompress() code = %v", code)
					}
				}
			})
		}
	}
}

// Uncovered scenarios:
// - Decompression with corrupted payload: covered for zstd and zlib, whose decoders carry
//   state between calls; omitted for lz4 and snappy, which build no state.
// - Raw-level compression for zstd/lz4: covered by adapter mapping tests but not executed here.
