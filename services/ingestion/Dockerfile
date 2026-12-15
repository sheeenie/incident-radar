# Multi-stage build: stage 1 has the whole Go toolchain (~300 MB) and compiles
# the program; stage 2 copies only the finished binary into a tiny image.

FROM golang:1.27-alpine AS build
WORKDIR /src
# Copy dependency files first so Docker can cache the download step.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ingestion ./cmd/ingestion

# "distroless" = no shell, no package manager: almost nothing to attack.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ingestion /ingestion
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/ingestion"]
