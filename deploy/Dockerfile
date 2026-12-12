# Stage 1: Build Dual-Mode Web Studio + Zero-Framework SDK
FROM node:22-alpine AS web-builder
RUN corepack enable
WORKDIR /src/web
COPY web/package.json ./
RUN pnpm install --ignore-scripts=false || pnpm install
COPY web/ ./
RUN pnpm run build

# Stage 2: Build Pure-Go Single Binary (Zero CGO, Zero Headless Chrome!)
FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /src/cmd/inkgrid/webui ./cmd/inkgrid/webui
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/inkgrid ./cmd/inkgrid

# Stage 3: Minimal Runtime (<45MB, Zero Chromium; TrueType CJK wqy-zenhei + embedded NotoSansSC subset)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates font-wqy-zenhei tzdata
WORKDIR /app
COPY --from=go-builder /out/inkgrid /app/inkgrid
ENV INKGRID_ADDR=:8080
ENV INKGRID_DATA_DIR=/app/data
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/app/inkgrid"]
