# Build from the repository root:
#   docker build -f services/consumer/Dockerfile -t go-ref-consumer .
FROM golang:1.27.4-alpine AS build

WORKDIR /src

# The workspace lists every module, so the image needs the full module set
# even though only the consumer binary is linked.
COPY go.work go.work.sum ./
COPY pkg ./pkg
COPY services ./services

WORKDIR /src/services/consumer/cmd/consumer

RUN CGO_ENABLED=0 go build -o /out/consumer .

FROM scratch AS final

WORKDIR /app

COPY --from=build /out/consumer /app/consumer

ENTRYPOINT ["/app/consumer"]
