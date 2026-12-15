# syntax=docker/dockerfile:1
# Benchmark image: pdfgen, WeasyPrint, headless Chromium and go-pdfkit on Debian.
# Build from the repository root:
#
#   docker build -f docs/benchmarks/Dockerfile -t pdfgen-bench .
#   docker run --rm pdfgen-bench
FROM debian:13 AS build
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gcc g++ libc6-dev xz-utils git \
    && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL https://go.dev/dl/go1.27.5.linux-amd64.tar.gz | tar -C /usr/local -xz
ENV PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
WORKDIR /src/pdfgen
COPY .github/scripts/install-zig.sh /tmp/install-zig.sh
RUN bash /tmp/install-zig.sh /opt/zig
COPY . .
# The same build as the release binaries: static, musl, HarfBuzz through cgo.
RUN CGO_ENABLED=1 GOAMD64=v1 \
    CC="/opt/zig/zig cc -target x86_64-linux-musl" \
    CXX="/opt/zig/zig c++ -target x86_64-linux-musl" \
    go build -trimpath -ldflags="-s -w -linkmode external -extldflags '-static -Wl,--strip-all'" \
        -o /out/pdfgen ./cmd/pdfgen
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pdfgen-nocgo ./cmd/pdfgen
WORKDIR /src/gopdfkit
COPY <<'EOF' main.go
package main

import (
	"os"
	"path/filepath"

	"github.com/go-pdfkit/html2pdf"
)

func main() {
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	abs, _ := filepath.Abs(os.Args[1])
	d, err := html2pdf.Export(string(src), html2pdf.Options{BaseURL: "file://" + abs})
	if err != nil {
		panic(err)
	}
	f, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := d.Write(f); err != nil {
		panic(err)
	}
}
EOF
RUN go mod init bench && go get github.com/go-pdfkit/html2pdf@v0.4.1 \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gopdfkit .

FROM debian:13
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        time python3 python3-venv nodejs npm fontconfig fonts-dejavu-core fonts-liberation2 \
        libpango-1.0-0 libpangoft2-1.0-0 libharfbuzz-subset0 ca-certificates \
    && rm -rf /var/lib/apt/lists/*
RUN python3 -m venv /opt/wp && /opt/wp/bin/pip install --no-cache-dir weasyprint==70.0
WORKDIR /bench
RUN npm i playwright@1.66.0 && npx playwright install --with-deps --only-shell chromium
COPY --from=build /out/ /usr/local/bin/
COPY docs/benchmarks docs/benchmarks
COPY testdata/bench testdata/bench
ENV PATH=/opt/wp/bin:$PATH NODE_PATH=/bench/node_modules
CMD ["python3", "docs/benchmarks/run.py", \
     "pdfgen=pdfgen -q {in} {out}", \
     "WeasyPrint=weasyprint {in} {out}", \
     "Chromium=node docs/benchmarks/chromium.js {in} {out}", \
     "go-pdfkit=gopdfkit {in} {out}"]
