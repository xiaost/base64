# Repository Guidelines

`github.com/xiaost/base64` is a SIMD-accelerated drop-in replacement for `encoding/base64`.
It must match the stdlib exactly in results, errors and panic values;
README.md lists the few accepted differences.

## Commands
```sh
go test -timeout 60s ./...
go test -tags purego -timeout 60s ./...
# On a Mac these run under Rosetta, which hides AVX2 without the variable;
# -count=1: the test cache ignores it.
GOARCH=amd64 go test -tags noavx2 -timeout 120s ./...                      # SSSE3
ROSETTA_ADVERTISE_AVX=1 GOARCH=amd64 go test -count=1 -timeout 120s ./...  # AVX2
go vet ./...
go test -timeout 60s -run '^$' -fuzz FuzzDecode -fuzztime 30s
go test -run '^$' -bench . -benchtime=200ms -timeout 60s ./...
```

## Rules
- Edit arm64 code only on arm64 hardware and amd64 code only on amd64
  hardware; Rosetta 2 does not count as amd64.
- Kernels consume only whole quanta of plain alphabet bytes;
  whatever they cannot reproduce exactly goes to `encoding/base64` whole.
- Test differentially against `encoding/base64` (`pairs()`, `noSIMD()`),
  including panic values, dst/src aliasing and each kernel's block edges;
  kernel changes must pass all four test commands.
- Keep commits narrow, with the platform in the subject:
  `arm64: ...`, `amd64: ...`, `purego: ...` or `all: ...`.
