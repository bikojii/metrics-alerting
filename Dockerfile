FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/server ./cmd/agent ./cmd/media

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
USER 65532:65532
CMD ["server","-a","0.0.0.0:8080"]
