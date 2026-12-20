FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vacant ./cmd/vacant

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN apk upgrade --no-cache
RUN addgroup -S -g 10001 vacant && adduser -S -u 10001 -G vacant -H -s /sbin/nologin vacant
RUN mkdir /data && chown 10001:10001 /data
COPY --from=build /out/vacant /usr/local/bin/vacant
ENV DATABASE_PATH=/data/vacant.db
USER 10001:10001
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD pidof vacant || exit 1
ENTRYPOINT ["/usr/local/bin/vacant"]
