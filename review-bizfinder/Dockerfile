FROM golang:1.26.3-bookworm AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/review-bizfinder .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/review-bizfinder /review-bizfinder

EXPOSE 8081

ENTRYPOINT ["/review-bizfinder"]
CMD ["api"]
