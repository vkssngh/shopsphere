# Stage 1: compile. This image has the whole Go toolchain.
FROM golang:1.25-alpine AS build
WORKDIR /src

# Copy the module files first, so Docker caches the downloaded dependencies.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Stage 2: run. Only the binary is copied over.
FROM alpine:3.22
RUN adduser -D -u 10001 app
USER app
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
ENTRYPOINT ["api"]
