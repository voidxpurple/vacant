FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vacant ./cmd/vacant
# why: no shell in the final image, so runtime directories are prepared here for UID 1000 (Discloud S22)
RUN install -d -o 1000 -g 1000 -m 0755 /out/data /out/home/discloud

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build --chown=1000:1000 /out/data /data
COPY --from=build --chown=1000:1000 /out/home/discloud /home/discloud
COPY --from=build /out/vacant /usr/local/bin/vacant
ENV DATABASE_PATH=/data/vacant.db
# why: Discloud starts containers and requires code and volume ownership as UID 1000:1000 (S22)
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/vacant"]
