# syntax=docker/dockerfile:1

FROM golang:1.27.4-alpine AS development
WORKDIR /src
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server ./
CMD ["go", "run", "./cmd/server"]

FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot AS runner
WORKDIR /
COPY --from=build /out/server /server
COPY third_party/waveterm /licenses/waveterm
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
