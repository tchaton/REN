# REN v1.0 Reference SDKs

All reference SDKs are **zero-dependency** (standard library only), implement the full REN v1.0 specification (`Parse`, `PickSafeNonce`, `WriteNonceBlock`, `SanitizeSingleLineValue`, `SanitizeUntrustedSingleLine`, `CapNonceOutputCleanly`, `ParseHeaderTokens`, `ParseEdgeDepth`, and `ReadIntervalLedger`), and validate continuously against [`../conformance/vectors.json`](../conformance/vectors.json) and every `.ren` file in [`../examples/`](../examples/).

| Language | Directory | Runtime Requirement | Run Tests |
| :--- | :--- | :--- | :--- |
| **Go** | [`go/`](go/) | Go 1.22+ | `cd go && go vet ./... && go test -race -v ./...` |
| **Python** | [`python/`](python/) | Python 3.10+ | `cd python && python3 -m unittest discover -s tests -v` |
| **TypeScript / Node.js** | [`typescript/`](typescript/) | Node.js 18+ (pure ESM + `.d.ts`) | `cd typescript && node --test test/conformance.test.mjs` |
