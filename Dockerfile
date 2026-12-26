# A static Go binary in an image with no shell, running as nobody.
FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /travelhub ./cmd/travelhub

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /travelhub /travelhub
ENV TRAVELHUB_ADDR=:8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --start-interval=1s --retries=3 CMD ["/travelhub", "health"]
ENTRYPOINT ["/travelhub"]
