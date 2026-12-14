# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/coingo ./cmd/coingo

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/coingo /coingo
ENTRYPOINT ["/coingo"]
