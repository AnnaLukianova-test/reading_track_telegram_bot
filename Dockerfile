FROM golang:1.25.11-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/app ./cmd/app

FROM alpine:3.21

RUN apk add --no-cache ca-certificates

COPY --from=build /out/app /app

ENTRYPOINT ["/app"]
