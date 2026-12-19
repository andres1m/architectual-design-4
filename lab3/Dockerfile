FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -o /trading ./cmd/trading

FROM alpine:3.23
WORKDIR /app
COPY --from=build /trading .
COPY migrations migrations
USER 65534:65534
ENTRYPOINT ["./trading"]
