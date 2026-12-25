FROM golang:1.27-alpine AS source
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party third_party
RUN go mod download
COPY . .

# Only runs when asked for: docker build --target test .
FROM source AS test
RUN go vet ./... && go test ./...

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ ./cmd/... && mkdir /empty

# The single sign-on plugin: docker build --target oauth .
FROM gcr.io/distroless/static-debian13:nonroot AS oauth
COPY --from=build /out/oauth-plugin /oauth-plugin
USER 1000:1000
EXPOSE 9100
HEALTHCHECK --interval=30s --timeout=5s CMD ["/oauth-plugin", "healthcheck"]
ENTRYPOINT ["/oauth-plugin"]

# The manager, which is what a plain build makes. Distroless: CA certificates and time zones, and no shell or package manager.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/traefik-manager /traefik-manager
# A new named volume takes its owner from here.
COPY --from=build --chown=1000:1000 /empty /data
USER 1000:1000
EXPOSE 9000
HEALTHCHECK --interval=30s --timeout=5s CMD ["/traefik-manager", "healthcheck"]
ENTRYPOINT ["/traefik-manager"]
