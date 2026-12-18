# lab for the scheduled rotation (platform/secrets-rotation): GitHub Actions builds it from master
# (.github/workflows/lab-image.yaml), the sandbox locally (scripts/build-lab-image)
FROM docker.io/library/golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /lab ./cmd/lab

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
# distroless's nonroot user, stated so the scan (scripts/check-iac) sees it
USER 65532:65532
COPY --from=build /lab /lab
ENTRYPOINT ["/lab"]
