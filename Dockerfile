# Build step: compile midsave, the demo programs and this service
FROM golang:1.26 AS build
WORKDIR /src
RUN git clone https://github.com/sharanyashetty013-droid/midsave.git
RUN cd midsave && CGO_ENABLED=0 go build -o /out/midsave ./cmd/midsave \
 && CGO_ENABLED=0 go build -o /out/writer ./examples/writer \
 && CGO_ENABLED=0 go build -o /out/badwriter ./examples/badwriter \
 && CGO_ENABLED=0 go build -o /out/check ./examples/check
COPY . /svc
RUN cd /svc && CGO_ENABLED=0 go build -o /out/crash-service .

# Run step: a tiny image with only the programs
FROM gcr.io/distroless/static
COPY --from=build /out /app
WORKDIR /app
ENV BIN_DIR=/app PORT=8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/crash-service"]
