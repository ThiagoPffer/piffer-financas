# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/ThiagoPffer/piffer-financas/api/internal/httpapi.Version=${VERSION}" \
    -o /out/api ./cmd/api \
 && mkdir -p /out/data /out/pki /out/backup

# distroless: sem shell, já traz ca-certificates e tzdata, roda como nonroot (65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /usr/local/bin/api
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/pki /pki
COPY --from=build --chown=65532:65532 /out/backup /backup
ENV FIN_ADDR=:8080 FIN_DB_PATH=/data/financas.db FIN_PKI_DIR=/pki FIN_BACKUP_DIR=/backup TZ=America/Sao_Paulo
VOLUME ["/data", "/pki", "/backup"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD ["/usr/local/bin/api", "-healthcheck"]
ENTRYPOINT ["/usr/local/bin/api"]
