# Repository Guidelines

`github.com/xiaost/base64` is a SIMD-accelerated drop-in replacement for `encoding/base64`.
It must match the stdlib exactly in results, errors and panic values;
README.md lists the few accepted differences.

## Commands
```sh
go test -timeout 60s ./...
go test -tags purego -timeout 60s ./...
# -count=1: the test cache ignores ROSETTA_ADVERTISE_AVX.
GOARCH=amd64 go test -count=1 -timeout 120s ./...                          # SSSE3 under Rosetta
ROSETTA_ADVERTISE_AVX=1 GOARCH=amd64 go test -count=1 -timeout 120s ./...  # AVX2 under Rosetta
go vet ./...
go test -timeout 60s -run '^$' -fuzz FuzzDecode -fuzztime 30s
go test -run '^$' -bench . -benchtime=200ms -timeout 60s ./...
```

## Rules
- Kernels consume only whole quanta of plain alphabet bytes;
  whatever they cannot reproduce exactly goes to `encoding/base64` whole.
- Test differentially against `encoding/base64` (`pairs()`, `noSIMD()`),
  including panic values, dst/src aliasing and each kernel's block edges;
  kernel changes must pass all four test commands.
- Keep commits narrow, with the platform in the subject:
  `arm64: ...`, `amd64: ...`, `purego: ...` or `all: ...`.
