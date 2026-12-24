# Tahap 1: aplikasi React
FROM node:22-alpine AS web
WORKDIR /src/web-react
COPY web-react/package.json web-react/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web /src/web
COPY web-react ./
RUN npm run build

# Tahap 2: server Go
FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server ./
ARG COMMIT=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X tiketkampus/internal/web.Commit=$COMMIT" \
    -o /tiketkampus ./cmd/tiketkampus

# Tahap 3: yang dikirim. Tanpa shell, tanpa npm, tanpa kompilator.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=server /tiketkampus /tiketkampus
COPY --from=web /src/web-react/dist /web
ENV TIKET_WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/tiketkampus"]
