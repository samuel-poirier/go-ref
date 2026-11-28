# Build from the repository root:
#   docker build -f services/publisher/Dockerfile -t go-ref-publisher .
FROM golang:1.27.4-alpine AS build

WORKDIR /src

# The workspace lists every module, so the image needs the full module set
# even though only the publisher binary is linked.
COPY go.work go.work.sum ./
COPY pkg ./pkg
COPY services ./services

WORKDIR /src/services/publisher/cmd/publisher

RUN CGO_ENABLED=0 go build -o /out/publisher .

FROM scratch AS final

WORKDIR /app

COPY --from=build /out/publisher /app/publisher

ENTRYPOINT ["/app/publisher"]
