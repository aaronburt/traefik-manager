# Built on the machine's own architecture, also when the image is for another one.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS source
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party third_party
RUN go mod download
COPY . .

# Only runs when asked for: docker build --target test .
FROM source AS test
RUN go vet ./... && go test ./...

# Only runs when asked for: docker build --target vulnerabilities .
FROM source AS vulnerabilities
RUN go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

FROM source AS build
ARG TARGETOS TARGETARCH VERSION=dev
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
RUN go build -trimpath -ldflags "-s -w -X github.com/aaronburt/traefik-manager/internal/version.Version=$VERSION" -o /out/ ./cmd/... && mkdir /empty
# The licences of everything in the programs, which have to come along with them.
RUN go list -deps -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' ./cmd/... | sort -u | while read -r module dir; do \
      for file in "$dir"/LICEN[CS]E* "$dir"/COPYING* "$dir"/NOTICE*; do \
        if [ -f "$file" ]; then mkdir -p "/licenses/$module" && cp "$file" "/licenses/$module/"; fi; \
      done; \
    done && cp "$(go env GOROOT)/LICENSE" /licenses/go-LICENSE

# The single sign-on plugin: docker build --target oauth .
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS oauth
COPY --from=build /out/oauth-plugin /oauth-plugin
COPY --from=build /licenses /licenses
USER 1000:1000
EXPOSE 9100
HEALTHCHECK --interval=30s --timeout=5s CMD ["/oauth-plugin", "healthcheck"]
ENTRYPOINT ["/oauth-plugin"]

# The manager, which is what a plain build makes. Distroless: CA certificates and time zones, and no shell or package manager.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/traefik-manager /traefik-manager
COPY --from=build /licenses /licenses
# A new named volume takes its owner from here.
COPY --from=build --chown=1000:1000 /empty /data
USER 1000:1000
EXPOSE 9000
HEALTHCHECK --interval=30s --timeout=5s CMD ["/traefik-manager", "healthcheck"]
ENTRYPOINT ["/traefik-manager"]
