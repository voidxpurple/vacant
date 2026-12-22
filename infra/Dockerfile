FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY config/lever-companies.yaml /src/config/lever-companies.yaml
COPY specs/003-job-model/contracts/aliases.yaml /src/specs/003-job-model/contracts/aliases.yaml
COPY specs/003-job-model/contracts/language-policy.yaml /src/specs/003-job-model/contracts/language-policy.yaml
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/vacant ./cmd/vacant
# why: no shell in the final image, so runtime directories are prepared here for UID 1000 (Discloud S22)
RUN install -d -o 1000 -g 1000 -m 0755 /out/data /out/home/discloud /out/app
# why: collect.go opens these paths from the working directory; 0444 keeps them readable by UID 1000
RUN for file in config/lever-companies.yaml specs/003-job-model/contracts/aliases.yaml specs/003-job-model/contracts/language-policy.yaml; do \
      install -D -o 1000 -g 1000 -m 0444 "/src/$file" "/out/app/$file" || exit 1; \
    done

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build --chown=1000:1000 /out/data /data
COPY --from=build --chown=1000:1000 /out/home/discloud /home/discloud
COPY --from=build --chown=1000:1000 /out/app /app
COPY --from=build /out/vacant /usr/local/bin/vacant
WORKDIR /app
ENV DATABASE_PATH=/data/vacant.db
# why: Discloud starts containers and requires code and volume ownership as UID 1000:1000 (S22)
USER 1000:1000
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
  CMD ["/usr/local/bin/vacant", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/vacant"]
