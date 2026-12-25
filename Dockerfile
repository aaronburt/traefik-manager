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
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /traefik-manager ./cmd/traefik-manager && mkdir /empty

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /traefik-manager /traefik-manager
# A new named volume takes its owner from here.
COPY --from=build --chown=1000:1000 /empty /data
COPY --from=build --chown=1000:1000 /empty /tmp
USER 1000:1000
EXPOSE 9000
HEALTHCHECK --interval=30s --timeout=5s CMD ["/traefik-manager", "healthcheck"]
ENTRYPOINT ["/traefik-manager"]
