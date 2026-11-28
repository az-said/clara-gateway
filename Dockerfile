# Runs the full Clara demo (fixture airline + browser worker + gateway) in one container.
# Build:  docker build -t clara-demo .
# Run:    docker run -p 8080:8080 clara-demo

FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/clara ./services/clara/cmd/clara-demo

# go-rod base image ships a pinned Chromium.
FROM ghcr.io/go-rod/rod:latest
COPY --from=build /out/clara /usr/local/bin/clara
ENV CLARA_GATEWAY_LISTEN=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/clara"]
