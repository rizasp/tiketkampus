# syntax=docker/dockerfile:1
# Tahap 1: aplikasi React. Hasilnya berkas teks, sama di semua prosesor.
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web-react
COPY web-react/package.json web-react/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts
COPY web /src/web
COPY web-react ./
RUN npm run build

# Tahap 2: tiga program Go. Kompilatornya berjalan di prosesor kita, dan
# menghasilkan program untuk prosesor tujuan.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server ./
ARG TARGETOS TARGETARCH COMMIT=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X tiketkampus/internal/web.Commit=$COMMIT" \
    -o /program/ ./cmd/tiketkampus ./cmd/pembayaran ./cmd/notifikasi

# Tahap 3: yang dikirim. Tanpa shell, tanpa npm, tanpa kompilator.
# Satu image untuk tiga layanan. compose.yaml memilih programnya, dan
# setiap layanan boleh memakai versi image yang berbeda (Subbab 24.10).
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=server /program/ /
COPY --from=web /src/web-react/dist /web
ENV TIKET_WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/tiketkampus"]
